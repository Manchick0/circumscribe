package main

import (
	"circumscribe/ast"
	"circumscribe/env"
	"circumscribe/flow"
	"circumscribe/parser"
	"circumscribe/pat"
	"circumscribe/sgr"
	"circumscribe/source"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const USAGE = `usage: circumscribe <command> <args> [...flags]

A general-purpose macro substitution tool.

substitute <path>      Substitute either the provided file or all circumscribed
                       files within the provided directory, recursively. A file
                       is substituted to the stdout, which may be altered with
                       the [-o <path>] flag.

                       [-o <path>]          Substitute to the provided directory instead,
                       [--output <path>]    mirroring the structure of the source one.

                       [-c <path>]          Read definitions from the given path
                       [--context <path>]   instead of the usual '.circumscribe';
                                            May be repeated.

                       [-std | -awk]        Only use the standard library, do not
                       [--standard]         require '.circumscribe'.

                       [-m | --mirror]      When substituting a directory, copy
                                            the rest of the directory unchanged.

                       [-s | --silent]      Do not report the substitution progress.

evaluate <expression>  Evaluate the given expression, with regard to the definitions 
                       in the appropriate context file.

                       [-c <path>]         Read definitions from the given path
                       [--context <path>]  instead of the usual '.circumscribe'.
                                           May be repeated.

                       [-std | -awk]        Only use the standard library, do not
                       [--standard]         require '.circumscribe'.

infer <identifier>     Infer the type the given macro, with regard to the definitions 
                       in the appropriate context file.

                       [-c <path>]         Read definitions from the given path
                       [--context <path>]  instead of the usual '.circumscribe'.
                                           May be repeated.

                       [-std | -awk]        Only use the standard library, do not
                       [--standard]         require '.circumscribe'.

init                   Initialize a '.circumscribe' file in the current working
                       directory.

                       [-e | --empty]  An empty '.circumscribe'.

                       [-f | --force]  Overwrite the existing '.circumscribe', if
                                       one is present.

version                Display the version information of the circumscribe binary.

help                   Display this help message.
`
const DEFAULT = `def greeting: greet(|Marie|)

def greet(name):
	|Hello, <name>!|
`

const ROOT = "CIRCUMSCRIBE_ROOT"
const STANDARD = "standard.circumscribe"

// A RegExp representing a *circumscribed*
// basename in form of <name>(.extension).
var Circumscribed = regexp.MustCompile(`^<(.*)>(?:\.(.*))?$`)

// The version of the circumscribe executable,
// passed with the linker flags.
var version string

var (
	// trim()
	// ---
	// Trim the leading and trailing
	// whitespace from the given source.
	StdTrim = &ast.Macro{
		Identifier: "trim",
		Parameters: []ast.Parameter{{"source", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				source, _ := envm.Traverse("source")
				snippet, err := source.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					return strings.TrimSpace(snippet), nil, nil
				}
				return snippet, nil, err
			},
			Pattern: pat.StdAny,
			Impure:  false,
		},
		Pattern: pat.StdAny,
		Impure:  false,
	}
	// length()
	// ---
	// Compute the length of the given snippet in runes.
	StdLength = &ast.Macro{
		Identifier: "length",
		Parameters: []ast.Parameter{{"source", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				source, _ := envm.Traverse("source")
				snippet, err := source.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					return strconv.Itoa(utf8.RuneCountInString(snippet)), nil, nil
				}
				return snippet, nil, err
			},
			Pattern: pat.StdNatural,
			Impure:  false,
		},
		Pattern: pat.StdNatural,
		Impure:  false,
	}
	// tail()
	// ---
	// Compute the tail of the given snippet.
	StdTail = &ast.Macro{
		Identifier: "tail",
		Parameters: []ast.Parameter{{"source", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				source, _ := envm.Traverse("source")
				snippet, err := source.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					_, len := utf8.DecodeRuneInString(snippet)
					return snippet[len:], nil, nil
				}
				return snippet, nil, err
			},
			Pattern: pat.StdAny,
			Impure:  false,
		},
		Pattern: pat.StdAny,
		Impure:  false,
	}
	// head()
	// ---
	// Compute the head of the given snippet.
	StdHead = &ast.Macro{
		Identifier: "head",
		Parameters: []ast.Parameter{{"source", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				source, _ := envm.Traverse("source")
				snippet, err := source.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					_, len := utf8.DecodeRuneInString(snippet)
					return snippet[:len], nil, nil
				}
				return snippet, nil, err
			},
			Pattern: pat.Sum(pat.StdW, pat.StdE),
			Impure:  false,
		},
		Pattern: pat.Sum(pat.StdW, pat.StdE),
		Impure:  false,
	}
	// env()
	// ---
	// Return the provided environment variable.
	StdEnv = &ast.Macro{
		Identifier: "env",
		Parameters: []ast.Parameter{{"name", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				name, _ := envm.Traverse("name")
				snippet, err := name.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					return os.Getenv(snippet), nil, nil
				}
				return snippet, nil, err
			},
			Pattern: pat.StdAny,
			Impure:  true,
		},
		Pattern: pat.StdAny,
		Impure:  true,
	}
	// read()
	// ---
	// Read the contents of the provided path,
	// resolved against the current working
	// directory, unless absolute.
	StdRead = &ast.Macro{
		Identifier: "read",
		Parameters: []ast.Parameter{{"path", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				path, _ := envm.Traverse("path")
				snippet, err := path.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					path, err := func() (string, error) {
						cwd, err := os.Getwd()
						if err == nil {
							if filepath.IsAbs(snippet) {
								return filepath.Clean(snippet), nil
							}
							return filepath.Join(cwd, snippet), nil
						}
						return "", err
					}()
					if err == nil {
						content, err := os.ReadFile(path)
						return string(content), nil, err
					}
					return "", nil, err
				}
				return snippet, nil, err
			},
			Pattern: pat.StdAny,
			Impure:  true,
		},
		Pattern: pat.StdAny,
		Impure:  true,
	}
	// shell()
	// ---
	// Execute the given shell
	// command. Here be dragons!
	//
	// - I sincerely hope this
	// works on the niche gaming
	// OS too.
	StdShell = &ast.Macro{
		Identifier: "read",
		Parameters: []ast.Parameter{{"expression", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				expression, _ := envm.Traverse("expression")
				snippet, err := expression.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					var stdout, stderr strings.Builder
					cmd := func() *exec.Cmd {
						if runtime.GOOS == "windows" {
							return exec.Command("cmd", "/C", snippet)
						}
						return exec.Command("sh", "-c", snippet)
					}()
					cmd.Stdout = &stdout
					cmd.Stderr = &stderr
					err := cmd.Run()
					if err != nil {
						// On a non-zero exit code,
						// return the captured stderr
						// as the error.
						if _, ok := errors.AsType[*exec.ExitError](err); ok {
							return "", nil, errors.New(stderr.String())
						}
						return "", nil, err
					}
					return strings.TrimRight(stdout.String(), "\x0A"), nil, nil
				}
				return snippet, nil, err
			},
			Pattern: pat.StdAny,
			Impure:  true,
		},
		Pattern: pat.StdAny,
		Impure:  true,
	}
	// lowercase()
	// ---
	// Convert the given source to
	// the lowercase equivalent.
	StdEval = &ast.Macro{
		Identifier: "eval",
		Parameters: []ast.Parameter{{"expression", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				expression, _ := envm.Traverse("expression")
				snippet, err := expression.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					reader := source.NewReader("eval", snippet)
					expression, err := parser.ReadExpression(&reader, parser.PrecAll, false)
					if err == nil {
						_, err := ast.Compile(expression, *envm.Root, *envp.Root)
						if err == nil {
							return ast.Evaluate(expression, *envm.Root, *envp.Root, recursion)
						}
						return "", nil, err
					}
					return "", nil, err
				}
				return snippet, nil, err
			},
			Pattern: pat.StdAny,
			Impure:  true,
		},
		Pattern: pat.StdAny,
		Impure:  true,
	}
	// ord()
	// ---
	// Compute the ordinal of the given character.
	StdOrd = &ast.Macro{
		Identifier: "ord",
		Parameters: []ast.Parameter{{"w", pat.StdW}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				w, _ := envm.Traverse("w")
				snippet, err := w.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					r, _ := utf8.DecodeRuneInString(snippet)
					return strconv.Itoa(int(r)), nil, nil
				}
				return snippet, nil, err
			},
			Pattern: pat.StdNatural,
			Impure:  false,
		},
		Pattern: pat.StdNatural,
		Impure:  false,
	}
	// chr()
	// ---
	// Compute the character for the given ordinal.
	StdChr = &ast.Macro{
		Identifier: "chr",
		Parameters: []ast.Parameter{{"ord", pat.StdNatural}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				ord, _ := envm.Traverse("ord")
				snippet, err := ord.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					ord, err := strconv.ParseInt(snippet, 10, 32)
					if err == nil && ord <= 0x10FFFF {
						return string(rune(ord)), nil, nil
					}
					return "", nil, fmt.Errorf("Ordinal '%s' is not within the Unicode range", snippet)
				}
				return snippet, nil, err
			},
			Pattern: pat.StdW,
			Impure:  false,
		},
		Pattern: pat.StdW,
		Impure:  false,
	}
	// reverse()
	// ---
	// Reverse the given snippet.
	StdReverse = &ast.Macro{
		Identifier: "reverse",
		Parameters: []ast.Parameter{{"source", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				source, _ := envm.Traverse("source")
				snippet, err := source.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					var buffer strings.Builder
					var source = snippet
					for len(source) > 0 {
						c, l := utf8.DecodeLastRuneInString(source)
						source = source[:len(source)-l]
						buffer.WriteRune(c)
					}
					return buffer.String(), nil, nil
				}
				return snippet, nil, err
			},
			Pattern: pat.StdAny,
			Impure:  false,
		},
		Pattern: pat.StdAny,
		Impure:  false,
	}
	// contains()
	// ---
	// Determine whether the given
	// source contains the given
	// snippet.
	StdContains = &ast.Macro{
		Identifier: "contains",
		Parameters: []ast.Parameter{{"haystack", pat.StdAny}, {"needle", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				haystack, _ := envm.Traverse("haystack")
				needle, _ := envm.Traverse("needle")
				source, err := haystack.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					needle, err := needle.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
					if err == nil {
						if strings.Contains(source, needle) {
							return "true", nil, nil
						}
						return "false", nil, nil
					}
					return needle, nil, err
				}
				return source, nil, err
			},
			Pattern: pat.StdBoolean,
			Impure:  false,
		},
		Pattern: pat.StdBoolean,
		Impure:  false,
	}
	// uppercase()
	// ---
	// Convert the given source to
	// the uppercase equivalent.
	StdUppercase = &ast.Macro{
		Identifier: "uppercase",
		Parameters: []ast.Parameter{{"source", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				source, _ := envm.Traverse("source")
				snippet, err := source.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					return strings.ToUpper(snippet), nil, nil
				}
				return snippet, nil, err
			},
			Pattern: pat.StdAny,
			Impure:  false,
		},
		Pattern: pat.StdAny,
		Impure:  false,
	}
	// lowercase()
	// ---
	// Convert the given source to
	// the lowercase equivalent.
	StdLowercase = &ast.Macro{
		Identifier: "lowercase",
		Parameters: []ast.Parameter{{"source", pat.StdAny}},
		Body: ast.Native{
			Evaluate: func(envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], recursion int) (string, *ast.Bounce, error) {
				source, _ := envm.Traverse("source")
				snippet, err := source.Evaluate(*envm.Root, *envp.Root, []string{}, recursion)
				if err == nil {
					return strings.ToLower(snippet), nil, nil
				}
				return snippet, nil, err
			},
			Pattern: pat.StdAny,
			Impure:  false,
		},
		Pattern: pat.StdAny,
		Impure:  false,
	}
)

func main() {
	options, flags, err := parseArgs(os.Args[1:])
	if err == nil {
		if len(options) > 0 {
			if options[0] == "substitute" {
				if len(options) > 1 {
					path, err := func() (string, error) {
						if filepath.IsAbs(options[1]) {
							return filepath.Clean(options[1]), nil
						}
						cwd, err := os.Getwd()
						if err == nil {
							return filepath.Join(cwd, options[1]), nil
						}
						return cwd, err
					}()
					if err == nil {
						envm, envp, err := initEnvironment(flags)
						if err == nil {
							stat, err := os.Stat(path)
							if err == nil {
								if stat.IsDir() {
									err := substituteDir(path, envm, envp, flags)
									if err == nil {
										os.Exit(0)
									}
									fmt.Fprintln(os.Stderr, err)
									os.Exit(1)
								}
								err := substituteFile(path, envm, envp, flags)
								if err == nil {
									os.Exit(0)
								}
								fmt.Fprintln(os.Stderr, err)
								os.Exit(1)
							}
							fmt.Fprintln(os.Stderr, err)
							os.Exit(1)
						}
						fmt.Fprintln(os.Stderr, err)
						os.Exit(1)
					}
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				fmt.Fprint(os.Stderr, USAGE)
				os.Exit(1)
			}
			if options[0] == "evaluate" {
				if len(options) > 1 {
					envm, envp, err := initEnvironment(flags)
					if err == nil {
						reader := source.NewReader("evaluate", options[1])
						expression, err := parser.ReadExpression(&reader, parser.PrecAll, false)
						if err == nil {
							_, diagnostic := ast.Compile(expression, envm, envp)
							if diagnostic == nil {
								snippet, _, err := ast.Evaluate(expression, envm, envp, 0)
								if err == nil {
									fmt.Println(snippet)
									os.Exit(0)
								}
								fmt.Fprintln(os.Stderr, err)
								os.Exit(1)
							}
							fmt.Fprintln(os.Stderr, diagnostic)
							os.Exit(1)
						}
						fmt.Fprintln(os.Stderr, err)
						os.Exit(1)
					}
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				fmt.Fprint(os.Stderr, USAGE)
				os.Exit(1)
			}
			if options[0] == "infer" {
				if len(options) > 1 {
					envm, _, err := initEnvironment(flags)
					if err == nil {
						reader := source.NewReader("infer", options[1])
						position := reader.Position()
						identifier, err := reader.ReadIdentifier()
						if err == nil {
							macro, ok := envm.Traverse(identifier)
							if ok {
								var buffer strings.Builder
								fmt.Fprint(&buffer, func() string {
									if macro.Impure {
										return sgr.Escape(identifier, sgr.Cranberry)
									}
									return sgr.Escape(identifier, sgr.Lemon)
								}())
								fmt.Fprint(&buffer, " :: ")
								fmt.Fprint(&buffer, "(")
								for n, parameter := range macro.Parameters {
									if n > 0 {
										fmt.Fprint(&buffer, ", ")
									}
									fmt.Fprintf(&buffer, "%s", parameter.Pattern.Pretty(true, pat.PrecAll))
								}
								fmt.Fprint(&buffer, ")")
								fmt.Fprint(&buffer, " -> ")
								fmt.Fprintf(&buffer, "%s", macro.Pattern.Pretty(true, pat.PrecAll))
								fmt.Println(buffer.String())
								os.Exit(0)
							}
							fmt.Fprintln(os.Stderr, source.Diagnostic{
								Message: fmt.Sprintf("Could not resolve identifier '%s'", identifier),
								Excerpt: reader.Excerpt(position),
							})
							os.Exit(1)
						}
						fmt.Fprintln(os.Stderr, err)
						os.Exit(1)
					}
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				fmt.Fprint(os.Stderr, USAGE)
				os.Exit(1)
			}
			if options[0] == "init" {
				cwd, err := os.Getwd()
				if err == nil {
					path := filepath.Join(cwd, ".circumscribe")
					if _, err := os.Stat(path); err != nil || flags.force {
						if flags.empty {
							os.WriteFile(path, []byte{}, 0644)
							os.Exit(0)
						}
						os.WriteFile(path, []byte(DEFAULT), 0644)
						os.Exit(0)
					}
					fmt.Fprintln(os.Stderr, "circumscribe: '.circumscribe' already exists in the current working directory. Use '-f' to ignore.")
					os.Exit(1)
				}
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if options[0] == "version" {
				fmt.Printf("circumscribe %s\n", version)
				os.Exit(0)
			}
			if options[0] == "help" {
				fmt.Print(USAGE)
				os.Exit(0)
			}
			fmt.Fprint(os.Stderr, USAGE)
			os.Exit(1)
		}
		fmt.Fprint(os.Stderr, USAGE)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// Substitute a single file.
// ---
// This procedure is taken whenever 'circumscribe substitute'
// is called on a single file:
//
// circumscribe substitute foo.txt
//
// If neither [-o <path>] nor [--output <path>] were provided
// as CLI flags, the substitution is printed to the stdout.
// Otherwise, it is written to the provided path.
func substituteFile(path string, envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], flags Flags) error {
	cwd, err := os.Getwd()
	if err == nil {
		// The name used for the reader
		// is the relative path from cwd
		// to the file.
		name, err := filepath.Rel(cwd, path)
		if err == nil {
			content, err := os.ReadFile(path)
			if err == nil {
				s10n, err := substitute(name, string(content), envm, envp)
				if err == nil {
					// If neither [-o <path>] nor [--output <path>]
					// was provided, write to the stdout by default.
					if flags.output == nil {
						fmt.Print(s10n)
						return nil
					}
					// Otherwise, write to the provided path.
					return os.WriteFile(*flags.output, []byte(s10n), 0644)
				}
				return err
			}
			return err
		}
		return err
	}
	return err
}

func substituteDir(path string, envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern], flags Flags) error {
	return filepath.WalkDir(path, func(child string, dirent fs.DirEntry, err error) error {
		mode := dirent.Type()
		if mode.IsRegular() {
			parent := filepath.Dir(child)
			entry := filepath.Base(child)
			rel, err := filepath.Rel(path, child)
			if err == nil {
				content, err := os.ReadFile(child)
				if err == nil {
					// We should output elsewhere
					if flags.output != nil {
						submatch := Circumscribed.FindStringSubmatch(entry)
						sibling := filepath.Join(*flags.output, filepath.Dir(rel))
						if submatch != nil {
							err := os.MkdirAll(sibling, 0755)
							if err == nil {
								timestamp := time.Now()
								s10n, err := substitute(rel, string(content), envm, envp)
								elapsed := time.Since(timestamp)
								if err == nil {
									normalized := func() string {
										if len(submatch) > 1 {
											return fmt.Sprintf("%s.%s", submatch[1], submatch[2])
										}
										return submatch[1]
									}()
									if flags.report {
										fmt.Printf("+ %s %dms\n", sgr.Escape(rel, sgr.Lemon), elapsed.Milliseconds())
									}
									return os.WriteFile(filepath.Join(sibling, normalized), []byte(s10n), 0644)
								}
								return err
							}
							return err
						}
						// Otherwise, if 'mirror' is set,
						// copy the file unmodified.
						if flags.mirror {
							err := os.MkdirAll(sibling, 0755)
							if err == nil {
								if flags.report {
									fmt.Printf("- %s \n", sgr.Escape(rel, sgr.Slate))
								}
								return os.WriteFile(filepath.Join(sibling, entry), content, 0644)
							}
							return err
						}
						return nil
					}
					// Otherwise, substitute in-place.
					// ---
					// Since the 'mirror' flag has no effect
					// in this case, we only proceed if the
					// entry is circumscribed.
					submatch := Circumscribed.FindStringSubmatch(entry)
					if submatch != nil {
						s10n, err := substitute(rel, string(content), envm, envp)
						if err == nil {
							normalized := func() string {
								if len(submatch) > 1 {
									return fmt.Sprintf("%s.%s", submatch[1], submatch[2])
								}
								return submatch[1]
							}()
							return os.WriteFile(filepath.Join(parent, normalized), []byte(s10n), 0644)
						}
						return err
					}
					return nil
				}
				return err
			}
			return err
		}
		return nil
	})
}

// Subsitute the given content
// in the given environment.
// ---
// The 'name' ast.Parameter is
// the name under which a 'source.Reader'
// is created, and should be the
// name of the file being substituted.
//
// For better user experience,
// it is desired to always provide
// a path relative to the cwd
// as the name argument.
func substitute(name string, content string, envm env.Environment[*ast.Macro], envp env.Environment[pat.Pattern]) (string, error) {
	var reader source.Reader = source.NewReader(name, content)
	var buffer strings.Builder
	for reader.CanRead() {
		if reader.ReadOnly("<") {
			// <#...>
			if reader.ReadOnly("#") {
				for reader.CanRead() {
					if reader.IsAt(">") {
						reader.Read()
						break
					}
					reader.Read()
				}
				continue
			}
			body, diagnostic := parser.ReadExpression(&reader, parser.PrecAll, true)
			if diagnostic == nil {
				_, diagnostic := ast.Compile(body, envm, envp)
				if diagnostic == nil {
					snippet, _, diagnostic := ast.Evaluate(body, envm, envp, 0)
					if diagnostic == nil {
						buffer.WriteString(snippet)
						if reader.ReadSyntax(">") {
							continue
						}
						return buffer.String(), source.Diagnostic{
							Message: "Expected '>'",
							Excerpt: reader.PointExcerpt(),
						}
					}
					return buffer.String(), diagnostic
				}
				return buffer.String(), diagnostic
			}
			return buffer.String(), diagnostic
		}
		buffer.WriteRune(reader.Read())
	}
	return buffer.String(), nil
}

// Initialize the circumscribe environment
// from the appropriate context.
// ---
func initEnvironment(flags Flags) (env.Environment[*ast.Macro], env.Environment[pat.Pattern], error) {
	stdm, stdp, err := stdlib()
	if flags.standard {
		return stdm, stdp, err
	}
	if err == nil {
		cwd, err := os.Getwd()
		if err == nil {
			context, err := flags.ResolveContext()
			if err == nil {
				envm, envp := env.Environment[*ast.Macro]{
					Root:    nil,
					Parent:  &stdm,
					Entries: env.Layer[*ast.Macro]{},
				}, env.Environment[pat.Pattern]{
					Root:    nil,
					Parent:  &stdp,
					Entries: env.Layer[pat.Pattern]{},
				}
				// Self-hosting the userspace
				envm.Root, envp.Root = &envm, &envp
				for _, ctx := range context {
					content, err := os.ReadFile(ctx)
					if err == nil {
						name, err := filepath.Rel(cwd, ctx)
						if err == nil {
							reader := source.NewReader(name, string(content))
							for {
								entry, err := parser.ReadEntry(&reader)
								if err == nil {
									if entry != nil {
										if entry, ok := entry.(parser.Macro); ok {
											if _, ok := envm.Entries[entry.Identifier]; ok {
												return env.Environment[*ast.Macro]{},
													env.Environment[pat.Pattern]{},
													source.Diagnostic{
														Message: fmt.Sprintf("Duplicate declaration of '%s'", entry.Identifier),
														Excerpt: entry.Excerpt,
													}
											}
											envm.Entries[entry.Identifier] = entry.Macro
											continue
										}
										if entry, ok := entry.(parser.Pattern); ok {
											if _, ok := envp.Entries[entry.Identifier]; ok {
												return env.Environment[*ast.Macro]{},
													env.Environment[pat.Pattern]{},
													source.Diagnostic{
														Message: fmt.Sprintf("Duplicate declaration of '%s'", entry.Identifier),
														Excerpt: entry.Excerpt,
													}
											}
											envp.Entries[entry.Identifier] = entry.Pattern
											continue
										}
										panic(reflect.TypeOf(entry))
									}
									break
								}
								return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
							}
							continue
						}
						return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
					}
					return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
				}
				for _, entry := range envp.Entries {
					_, err := entry.Compile(envp, env.Branch[pat.Pattern]{})
					if err != nil {
						return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
					}
				}
				graph, err := flow.Graph(envm)
				if err == nil {
					sccs := flow.Tarjan(graph)
					for _, scc := range sccs {
						err := flow.Compile(scc, envm, envp)
						if err == nil {
							continue
						}
						return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
					}
					return envm, envp, nil
				}
				return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
			}
			return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
		}
		return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
	}
	return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
}

func stdlib() (env.Environment[*ast.Macro], env.Environment[pat.Pattern], error) {
	root, err := root()
	if err == nil {
		content, err := os.ReadFile(filepath.Join(root, STANDARD))
		if err == nil {
			reader := source.NewReader(STANDARD, string(content))
			envm, envp := env.Environment[*ast.Macro]{
				Root: nil,
				Parent: &env.Environment[*ast.Macro]{
					Root:   nil,
					Parent: nil,
					// Intrinsic
					Entries: env.Layer[*ast.Macro]{
						"contains'":  StdContains,
						"uppercase'": StdUppercase,
						"lowercase'": StdLowercase,
						"reverse'":   StdReverse,
						"length'":    StdLength,
						"shell'":     StdShell,
						"evaluate'":  StdEval,
						"head'":      StdHead,
						"tail'":      StdTail,
						"trim'":      StdTrim,
						"read'":      StdRead,
						"env'":       StdEnv,
						"chr'":       StdChr,
						"ord'":       StdOrd,
					},
				},
				Entries: env.Layer[*ast.Macro]{},
			}, env.Environment[pat.Pattern]{
				Root:    nil,
				Parent:  nil,
				Entries: env.Layer[pat.Pattern]{},
			}
			// Self-host the standard library
			envm.Root, envp.Root = &envm, &envp
			for {
				entry, err := parser.ReadEntry(&reader)
				if err != nil {
					return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
				}
				if entry != nil {
					if entry, ok := entry.(parser.Macro); ok {
						if _, ok := envm.Entries[entry.Identifier]; ok {
							return env.Environment[*ast.Macro]{},
								env.Environment[pat.Pattern]{},
								source.Diagnostic{
									Message: fmt.Sprintf("Duplicate declaration of '%s'", entry.Identifier),
									Excerpt: entry.Excerpt,
								}
						}
						envm.Entries[entry.Identifier] = entry.Macro
						continue
					}
					if entry, ok := entry.(parser.Pattern); ok {
						if _, ok := envp.Entries[entry.Identifier]; ok {
							return env.Environment[*ast.Macro]{},
								env.Environment[pat.Pattern]{},
								source.Diagnostic{
									Message: fmt.Sprintf("Duplicate declaration of '%s'", entry.Identifier),
									Excerpt: entry.Excerpt,
								}
						}
						envp.Entries[entry.Identifier] = entry.Pattern
						continue
					}
					panic(reflect.TypeOf(entry))
				}
				break
			}
			for _, entry := range envp.Entries {
				_, err := entry.Compile(envp, env.Branch[pat.Pattern]{})
				if err != nil {
					return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
				}
			}
			graph, err := flow.Graph(envm)
			if err == nil {
				sccs := flow.Tarjan(graph)
				for _, scc := range sccs {
					err := flow.Compile(scc, envm, envp)
					if err == nil {
						continue
					}
					return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
				}
				return envm, envp, nil
			}
			return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
		}
		return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
	}
	return env.Environment[*ast.Macro]{}, env.Environment[pat.Pattern]{}, err
}

func root() (string, error) {
	if path, ok := os.LookupEnv(ROOT); ok {
		stat, err := os.Stat(path)
		if err == nil {
			if stat.IsDir() {
				return path, nil
			}
			return "", fmt.Errorf("circumscribe: The set CIRCUMSCRIBE_ROOT '%s' must be a directory.", path)
		}
		return "", err
	}
	path, err := os.Executable()
	if err == nil {
		path, err := filepath.EvalSymlinks(path)
		if err == nil {
			return filepath.Dir(path), nil
		}
		return "", err
	}
	return "", err
}

// The CLI flags passed to the circumscribe
// executable. These are different from
// options: those are collected separately.
type Flags struct {
	output   *string  // The output path, or nil if none was given         (substitute)
	context  []string // The content file(s), empty if none were given     (evaluate, substitute, infer init)
	standard bool     // Whether to only include the standard library      (evaluate, substitute, infer)
	mirror   bool     // Whether to mirror the rest of the directory       (substitute)
	report   bool     // Whether to report the substitution progress.	   (substitute)
	force    bool     // Whether to create .circumscribe if one is present (init)
	empty    bool     // Whether to create an empty .circumscribe          (init)
}

// Compute the context file, containing
// the ast.Macro definitions.
// ---
// If a context was specified through [--context <path>]
// or [-c <path>], it is used as long as the file exists
// and is a regular file.
//
// If no context was specified, '.circumscribe' is resolved
// against the current working directory and used as the
// context instead.
//
// If no context was provided, yet '.circumscribe' does
// not exist, a different error is used in favor of the
// usual 'fs.ErrNotExist', since the existence of the
// file was never promised in the first place.
func (self Flags) ResolveContext() ([]string, error) {
	if len(self.context) == 0 {
		cwd, err := os.Getwd()
		if err == nil {
			path := filepath.Join(cwd, ".circumscribe")
			stat, err := os.Stat(path)
			if err == nil {
				mode := stat.Mode()
				if mode.IsRegular() {
					return []string{path}, nil
				}
				return nil, errors.New("circumscribe: '.circumscribe' in the current working directory isn't a regular file")
			}
			if errors.Is(err, fs.ErrNotExist) {
				return nil, errors.New("circumscribe: Could not locate '.circumscribe' in the current working directory. Perhaps 'circumscribe init'?")
			}
			return nil, err
		}
		return nil, err
	}
	for _, entry := range self.context {
		stat, err := os.Stat(entry)
		if err == nil {
			mode := stat.Mode()
			if mode.IsRegular() {
				continue
			}
			return nil, fmt.Errorf("circumscribe: '%s', provided as context, must be a regular file", entry)
		}
		return nil, err
	}
	return self.context, nil
}

func parseArgs(args []string) ([]string, Flags, error) {
	options := []string{}
	flags := Flags{
		output:   nil,
		context:  []string{},
		standard: false,
		mirror:   false,
		report:   true,
		force:    false,
		empty:    false,
	}
	for position := 0; position < len(args); position++ {
		argument := args[position]
		switch argument {
		case "--output", "-o":
			position++
			if position < len(args) {
				if filepath.IsAbs(args[position]) {
					output := filepath.Clean(args[position])
					flags.output = &output
					continue
				}
				cwd, err := os.Getwd()
				if err == nil {
					output := filepath.Join(cwd, args[position])
					flags.output = &output
					continue
				}
				return options, flags, err
			}
			return options, flags, fmt.Errorf("circumscribe: '%s' requires a positional argument", argument)
		case "--context", "-c":
			position++
			if position < len(args) {
				if filepath.IsAbs(args[position]) {
					context := filepath.Clean(args[position])
					flags.context = append(flags.context, context)
					continue
				}
				cwd, err := os.Getwd()
				if err == nil {
					context := filepath.Join(cwd, args[position])
					flags.context = append(flags.context, context)
					continue
				}
				return options, flags, err
			}
			return options, flags, fmt.Errorf("circumscribe: '%s' requires a positional argument", argument)
		case "--mirror", "-m":
			flags.mirror = true
			continue
		case "--force", "-f":
			flags.force = true
			continue
		case "--silent", "-s":
			flags.report = false
			continue
		case "--standard", "-std", "-awk":
			flags.standard = true
			continue
		case "--empty", "-e":
			flags.empty = true
			continue
		default:
			options = append(options, argument)
			continue
		}
	}
	return options, flags, nil
}
