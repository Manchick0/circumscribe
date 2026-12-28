package ast

import (
	"circumscribe/env"
	"circumscribe/pat"
	"circumscribe/source"
	"fmt"
	"math/big"
	"reflect"
	"strings"
)

// The 'recursion' limit
// ---
// Despite its name, the recursion limit
// does not inherently limit recursion,
// but merely the number of functions in
// a single evaluation of an expression.
const rlimit = 1024

// An expression.
// ---
// An expression is a single piece of code that
// may be evaluated to a snippet.
type Expression interface {
	Origin() *source.Excerpt
	expr()
}

type Bounce struct {
	Delegate  *Macro
	Arguments []string
}

// Compile the given expression, expecting
// it to conform to the given pattern.
// ---
func Expect(self Expression, envm env.Environment[*Macro], envp env.Environment[pat.Pattern], pattern pat.Pattern) (pat.Pattern, error) {
	from, err := Compile(self, envm, envp)
	if err == nil {
		if pattern != nil {
			left, err := from.Compile(envp, env.Branch[pat.Pattern]{})
			if err == nil {
				right, err := pattern.Compile(envp, env.Branch[pat.Pattern]{})
				if err == nil {
					complement := right.Complement()
					intersection := left.Intersection(complement)
					if intersection.IsMeaningful() {
						return nil, source.Diagnostic{
							Message: fmt.Sprintf("Pattern '%s' is not assignable to '%s'", from, pattern),
							Excerpt: self.Origin(),
						}
					}
					return from, nil
				}
				return nil, err
			}
			return nil, err
		}
		return from, nil
	}
	return nil, err
}

// Evaluate the given expression in the provided
// environment.
// ---
// Attempts to produce a snippet by evalauting
// the given expression. If an error occurs,
// it is returned instead. An expression must
// be compiled before it may be evaluated.
func Evaluate(self Expression, envm env.Environment[*Macro], envp env.Environment[pat.Pattern], recursion int) (string, *Bounce, error) {
	if self, ok := self.(Literal); ok {
		return self.Literal, nil, nil
	}
	if self, ok := self.(Snippet); ok {
		var buffer strings.Builder
		for _, child := range self.Children {
			snippet, bounce, diagnostic := Evaluate(child, envm, envp, recursion)
			if diagnostic == nil && bounce == nil {
				buffer.WriteString(snippet)
				continue
			}
			return snippet, bounce, diagnostic
		}
		return buffer.String(), nil, nil
	}
	if self, ok := self.(Call); ok {
		var buffer []string
		for _, argument := range self.Arguments {
			snippet, bounce, diagnostic := Evaluate(argument, envm, envp, recursion)
			if diagnostic == nil && bounce == nil {
				buffer = append(buffer, snippet)
				continue
			}
			return "", bounce, diagnostic
		}
		entry, _ := envm.Traverse(self.Identifier)
		snippet, err := entry.Evaluate(*envm.Root, *envp.Root, buffer, recursion)
		if err != nil {
			if _, ok := err.(source.Diagnostic); ok {
				return "", nil, err
			}
			return "", nil, source.Diagnostic{
				Message: err.Error(),
				Excerpt: self.Excerpt,
			}
		}
		return snippet, nil, nil
	}
	if self, ok := self.(Jump); ok {
		var buffer []string
		for _, argument := range self.Arguments {
			snippet, bounce, diagnostic := Evaluate(argument, envm, envp, recursion)
			if diagnostic == nil && bounce == nil {
				buffer = append(buffer, snippet)
				continue
			}
			return "", bounce, diagnostic
		}
		delegate, _ := envm.Traverse(self.Identifier)
		return "", &Bounce{
			Delegate:  delegate,
			Arguments: buffer,
		}, nil
	}
	if self, ok := self.(Switch); ok {
		source, bounce, diagnostic := Evaluate(self.Source, envm, envp, recursion)
		if diagnostic == nil && bounce == nil {
			for _, branch := range self.Branches {
				layer := branch.Grammar.Match(source)
				if layer != nil {
					buffer := env.Layer[*Macro]{}
					for name, snippet := range layer {
						buffer[name] = &Macro{
							Identifier: name,
							Pattern:    pat.Literal(snippet),
							Body: Literal{
								Literal: snippet,
								Excerpt: nil,
							},
						}
						continue
					}
					return Evaluate(branch.Body, env.Environment[*Macro]{
						Root:    envm.Root,
						Parent:  &envm,
						Entries: buffer,
					}, env.Environment[pat.Pattern]{
						Root:    envp.Root,
						Parent:  &envp,
						Entries: env.Layer[pat.Pattern]{},
					}, recursion)
				}
				continue
			}
			return Evaluate(self.Otherwise, envm, envp, recursion)
		}
		return source, bounce, diagnostic
	}
	if self, ok := self.(If); ok {
		condition, bounce, diagnostic := Evaluate(self.Condition, envm, envp, recursion)
		if diagnostic == nil && bounce == nil {
			if condition == "true" {
				return Evaluate(self.Body, envm, envp, recursion)
			}
			return Evaluate(self.Otherwise, envm, envp, recursion)
		}
		return condition, bounce, diagnostic
	}
	if self, ok := self.(Where); ok {
		bound, err := func() ([]string, error) {
			var buffer []string
			for _, binding := range self.Bindings {
				snippet, _, err := Evaluate(binding.Expression, envm, envp, recursion)
				if err == nil {
					buffer = append(buffer, snippet)
					continue
				}
				return nil, err
			}
			return buffer, nil
		}()
		if err == nil {
			return Evaluate(self.Body, env.Environment[*Macro]{
				Parent: &envm,
				Root:   envm.Root,
				Entries: func() env.Layer[*Macro] {
					buffer := env.Layer[*Macro]{}
					for n, binding := range self.Bindings {
						buffer[binding.Identifier] = &Macro{
							Identifier: binding.Identifier,
							Pattern:    pat.Literal(bound[n]),
							Body: Literal{
								Literal: bound[n],
								Excerpt: nil,
							},
						}
						continue
					}
					return buffer
				}(),
			}, env.Environment[pat.Pattern]{
				Parent:  &envp,
				Root:    envp.Root,
				Entries: env.Layer[pat.Pattern]{},
			}, recursion)
		}
		return "", nil, err
	}
	if self, ok := self.(Raise); ok {
		snippet, bounce, err := Evaluate(self.Expression, envm, envp, recursion)
		if err == nil && bounce == nil {
			return "", nil, source.Diagnostic{
				Message: snippet,
				Excerpt: self.Excerpt,
			}
		}
		return snippet, bounce, err
	}
	if self, ok := self.(Compare); ok {
		left, bounce, dignostic := Evaluate(self.Left, envm, envp, recursion)
		if dignostic == nil && bounce == nil {
			right, bounce, diagnostic := Evaluate(self.Right, envm, envp, recursion)
			if diagnostic == nil && bounce == nil {
				if left == right {
					return "true", nil, nil
				}
				return "false", nil, nil
			}
			return right, bounce, diagnostic
		}
		return left, bounce, dignostic
	}
	if self, ok := self.(And); ok {
		left, bounce, diagnostic := Evaluate(self.Left, envm, envp, recursion)
		if diagnostic == nil && bounce == nil {
			if left == "true" {
				return Evaluate(self.Right, envm, envp, recursion)
			}
			return "false", nil, nil
		}
		return left, bounce, diagnostic
	}
	if self, ok := self.(Or); ok {
		left, bounce, diagnostic := Evaluate(self.Left, envm, envp, recursion)
		if diagnostic == nil && bounce == nil {
			if left == "false" {
				return Evaluate(self.Right, envm, envp, recursion)
			}
			return "true", nil, nil
		}
		return left, bounce, diagnostic
	}
	if self, ok := self.(Not); ok {
		snippet, bounce, err := Evaluate(self.Expression, envm, envp, recursion)
		if err == nil && bounce == nil {
			if snippet == "true" {
				return "false", nil, nil
			}
			return "true", nil, nil
		}
		return snippet, bounce, err
	}
	if self, ok := self.(Satisfies); ok {
		snippet, bounce, err := Evaluate(self.Expression, envm, envp, recursion)
		if err == nil && bounce == nil {
			machine, _ := self.Pattern.Compile(envp, env.Branch[pat.Pattern]{})
			if machine.Satisfies(snippet) {
				return "true", nil, nil
			}
			return "false", nil, nil
		}
		return snippet, bounce, err
	}
	if self, ok := self.(Add); ok {
		left, bounce, diagnostic := Evaluate(self.Left, envm, envp, recursion)
		if diagnostic == nil && bounce == nil {
			right, bounce, diagnostic := Evaluate(self.Right, envm, envp, recursion)
			if diagnostic == nil && bounce == nil {
				left, _ := new(big.Int).SetString(left, 10)
				right, _ := new(big.Int).SetString(right, 10)
				sum := new(big.Int).Add(left, right)
				return sum.Text(10), nil, nil
			}
			return right, bounce, diagnostic
		}
		return left, bounce, diagnostic
	}
	if self, ok := self.(Sub); ok {
		left, bounce, diagnostic := Evaluate(self.Left, envm, envp, recursion)
		if diagnostic == nil && bounce == nil {
			right, bounce, diagnostic := Evaluate(self.Right, envm, envp, recursion)
			if diagnostic == nil && bounce == nil {
				left, _ := new(big.Int).SetString(left, 10)
				right, _ := new(big.Int).SetString(right, 10)
				if left.Cmp(right) > 0 {
					dif := new(big.Int).Sub(left, right)
					return dif.Text(10), nil, nil
				}
				return "0", nil, nil
			}
			return right, bounce, diagnostic
		}
		return left, bounce, diagnostic
	}
	if self, ok := self.(Mul); ok {
		left, bounce, diagnostic := Evaluate(self.Left, envm, envp, recursion)
		if diagnostic == nil && bounce == nil {
			right, bounce, diagnostic := Evaluate(self.Right, envm, envp, recursion)
			if diagnostic == nil && bounce == nil {
				left, _ := new(big.Int).SetString(left, 10)
				right, _ := new(big.Int).SetString(right, 10)
				product := new(big.Int).Mul(left, right)
				return product.Text(10), nil, nil
			}
			return right, bounce, diagnostic
		}
		return left, bounce, diagnostic
	}
	if self, ok := self.(Div); ok {
		left, bounce, diagnostic := Evaluate(self.Left, envm, envp, recursion)
		if diagnostic == nil && bounce == nil {
			right, bounce, diagnostic := Evaluate(self.Right, envm, envp, recursion)
			if diagnostic == nil && bounce == nil {
				left, _ := new(big.Int).SetString(left, 10)
				right, _ := new(big.Int).SetString(right, 10)
				if right.Cmp(big.NewInt(0)) != 0 {
					quotient := new(big.Int).Div(left, right)
					return quotient.Text(10), nil, nil
				}
				return "", nil, source.Diagnostic{
					Message: "Division by zero",
					Excerpt: self.Excerpt,
				}
			}
			return right, bounce, diagnostic
		}
		return left, bounce, diagnostic
	}
	if self, ok := self.(Less); ok {
		left, bounce, err := Evaluate(self.Left, envm, envp, recursion)
		if err == nil && bounce == nil {
			right, bounce, err := Evaluate(self.Right, envm, envp, recursion)
			if err == nil && bounce == nil {
				left, _ := new(big.Int).SetString(left, 10)
				right, _ := new(big.Int).SetString(right, 10)
				if left.Cmp(right) < 0 {
					return "true", nil, nil
				}
				return "false", nil, nil
			}
			return right, bounce, err
		}
		return left, bounce, err
	}
	if self, ok := self.(Greater); ok {
		left, bounce, err := Evaluate(self.Left, envm, envp, recursion)
		if err == nil && bounce == nil {
			right, bounce, err := Evaluate(self.Right, envm, envp, recursion)
			if err == nil && bounce == nil {
				left, _ := new(big.Int).SetString(left, 10)
				right, _ := new(big.Int).SetString(right, 10)
				if left.Cmp(right) > 0 {
					return "true", nil, nil
				}
				return "false", nil, nil
			}
			return right, bounce, err
		}
		return left, bounce, err
	}
	if self, ok := self.(Native); ok {
		return self.Evaluate(envm, envp, recursion)
	}
	panic(reflect.TypeOf(self))
}

// Compile the given expression in
// the provided environment.
// ---
// Traverses the AST of the given expression, performs
// all necessary type-checking, recursively simplifies
// the expression and infers its type.
//
// If an error occurs, it is returned. Otherwise, the
// simplified expression and its respective pattern is
// returned instead.
func Compile(self Expression, envm env.Environment[*Macro], envp env.Environment[pat.Pattern]) (pat.Pattern, error) {
	if self, ok := self.(Literal); ok {
		return pat.Literal(self.Literal), nil
	}
	if self, ok := self.(Snippet); ok {
		if len(self.Children) > 0 {
			buffer, err := Compile(self.Children[0], envm, envp)
			if err == nil {
				for _, child := range self.Children[1:] {
					pattern, err := Compile(child, envm, envp)
					if err == nil {
						buffer = pat.Product(buffer, pattern)
						continue
					}
					return nil, err
				}
				return buffer, nil
			}
			return nil, err
		}
		return pat.StdE, nil
	}
	if self, ok := self.(Call); ok {
		if macro, ok := envm.Traverse(self.Identifier); ok {
			if len(self.Arguments) == len(macro.Parameters) {
				if self.Bare && macro.Impure {
					return nil, source.Diagnostic{
						Message: fmt.Sprintf("Bare application of an impure macro '%s'", self.Identifier),
						Excerpt: self.Excerpt,
					}
				}
				for n, parameter := range macro.Parameters {
					argument := self.Arguments[n]
					_, err := Expect(argument, envm, envp, parameter.Pattern)
					if err == nil {
						continue
					}
					return nil, err
				}
				return macro.Pattern, nil
			}
			return nil, source.Diagnostic{
				Message: fmt.Sprintf("'%s' expects %d arguments, but %d were provided", self.Identifier, len(macro.Parameters), len(self.Arguments)),
				Excerpt: self.Excerpt,
			}
		}
		return nil, source.Diagnostic{
			Message: fmt.Sprintf("Could not resolve identifier '%s'", self.Identifier),
			Excerpt: self.Excerpt,
		}
	}
	if self, ok := self.(Jump); ok {
		if macro, ok := envm.Traverse(self.Identifier); ok {
			if len(self.Arguments) == len(macro.Parameters) {
				for n, parameter := range macro.Parameters {
					argument := self.Arguments[n]
					_, err := Expect(argument, envm, envp, parameter.Pattern)
					if err == nil {
						continue
					}
					return nil, err
				}
				return macro.Pattern, nil
			}
			return nil, source.Diagnostic{
				Message: fmt.Sprintf("'%s' expects %d arguments, but %d were provided", self.Identifier, len(macro.Parameters), len(self.Arguments)),
				Excerpt: self.Excerpt,
			}
		}
		return nil, source.Diagnostic{
			Message: fmt.Sprintf("Could not resolve identifier '%s'", self.Identifier),
			Excerpt: self.Excerpt,
		}
	}
	if self, ok := self.(Switch); ok {
		_, err := Compile(self.Source, envm, envp)
		if err == nil {
			enve, err := Under(self.Source, pat.Complement(func() pat.Pattern {
				// I'm pretty sure there can only ever be >=1 branches (?)
				if len(self.Branches) > 0 {
					buffer := self.Branches[0].Grammar.Pattern()
					for _, option := range self.Branches[1:] {
						buffer = pat.Sum(buffer, option.Grammar.Pattern())
					}
					return buffer
				}
				return pat.StdNever
			}()), envm, envp)
			other, err := Compile(self.Otherwise, enve, env.Environment[pat.Pattern]{
				Root:    envp.Root,
				Parent:  &envp,
				Entries: env.Layer[pat.Pattern]{},
			})
			if err == nil {
				buffer := other
				for _, option := range self.Branches {
					err := option.Grammar.Compile(envp)
					if err == nil {
						envf, err := Under(self.Source, option.Grammar.Pattern(), envm, envp)
						if err == nil {
							body, err := Compile(option.Body, env.Environment[*Macro]{
								Root:   envf.Root,
								Parent: &envf,
								Entries: func() env.Layer[*Macro] {
									buffer := env.Layer[*Macro]{}
									for _, binding := range option.Grammar.Bindings() {
										buffer[binding.Name] = &Macro{
											Identifier: binding.Name,
											Pattern:    binding.Pattern,
										}
									}
									return buffer
								}(),
							}, env.Environment[pat.Pattern]{
								Root:    envp.Root,
								Parent:  &envp,
								Entries: env.Layer[pat.Pattern]{},
							})
							if err == nil {
								buffer = pat.Sum(buffer, body)
								continue
							}
							return nil, err
						}
						return nil, err
					}
					return nil, err
				}
				return buffer, nil
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Where); ok {
		patterns, err := func() ([]pat.Pattern, error) {
			var buffer []pat.Pattern
			for _, binding := range self.Bindings {
				pattern, err := Compile(binding.Expression, envm, envp)
				if err == nil {
					buffer = append(buffer, pattern)
					continue
				}
				return nil, err
			}
			return buffer, nil
		}()
		if err == nil {
			return Compile(self.Body, env.Environment[*Macro]{
				Root:   envm.Root,
				Parent: &envm,
				Entries: func() env.Layer[*Macro] {
					buffer := env.Layer[*Macro]{}
					for n, binding := range self.Bindings {
						buffer[binding.Identifier] = &Macro{
							Identifier: binding.Identifier,
							Pattern:    patterns[n],
						}
						continue
					}
					return buffer
				}(),
			}, env.Environment[pat.Pattern]{
				Root:    envp.Root,
				Parent:  &envp,
				Entries: env.Layer[pat.Pattern]{},
			})
		}
		return nil, err
	}
	if self, ok := self.(If); ok {
		_, err := Expect(self.Condition, envm, envp, pat.StdBoolean)
		if err == nil {
			analysis, err := Analyze(self.Condition, envm, envp)
			if err == nil {
				envf, err := Refine(analysis, envm, envp)
				if err == nil {
					body, err := Compile(self.Body, envf, env.Environment[pat.Pattern]{
						Root:    envp.Root,
						Parent:  &envp,
						Entries: env.Layer[pat.Pattern]{},
					})
					if err == nil {
						enve, err := Refine(analysis.Complement(), envm, envp)
						if err == nil {
							other, err := Compile(self.Otherwise, enve, env.Environment[pat.Pattern]{
								Root:    envp.Root,
								Parent:  &envp,
								Entries: env.Layer[pat.Pattern]{},
							})
							if err == nil {
								return pat.Sum(body, other), nil
							}
							return nil, err
						}
						return nil, err
					}
					return nil, err
				}
				return nil, err
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Raise); ok {
		_, err := Compile(self.Expression, envm, envp)
		if err == nil {
			return pat.StdNever, nil
		}
		return nil, err
	}
	if self, ok := self.(Compare); ok {
		_, err := Compile(self.Left, envm, envp)
		if err == nil {
			_, err := Compile(self.Right, envm, envp)
			if err == nil {
				return pat.StdBoolean, nil
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Satisfies); ok {
		_, err := Compile(self.Expression, envm, envp)
		if err == nil {
			_, err := self.Pattern.Compile(envp, env.Branch[pat.Pattern]{})
			if err == nil {
				return pat.StdBoolean, nil
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(And); ok {
		_, err := Expect(self.Left, envm, envp, pat.StdBoolean)
		if err == nil {
			analysis, err := Analyze(self.Left, envm, envp)
			if err == nil {
				environment, err := Refine(analysis, envm, envp)
				if err == nil {
					_, err := Expect(self.Right, environment, env.Environment[pat.Pattern]{
						Root:    envp.Root,
						Parent:  &envp,
						Entries: env.Layer[pat.Pattern]{},
					}, pat.StdBoolean)
					if err == nil {
						return pat.StdBoolean, nil
					}
					return nil, err
				}
				return nil, err
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Or); ok {
		_, err := Expect(self.Left, envm, envp, pat.StdBoolean)
		if err == nil {
			analysis, err := Analyze(self.Left, envm, envp)
			if err == nil {
				environment, err := Refine(analysis.Complement(), envm, envp)
				if err == nil {
					_, err := Expect(self.Right, environment, env.Environment[pat.Pattern]{
						Root:    envp.Root,
						Parent:  &envp,
						Entries: env.Layer[pat.Pattern]{},
					}, pat.StdBoolean)
					if err == nil {
						return pat.StdBoolean, nil
					}
					return nil, err
				}
				return nil, err
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Not); ok {
		_, err := Expect(self.Expression, envm, envp, pat.StdBoolean)
		if err == nil {
			return pat.StdBoolean, nil
		}
		return nil, err
	}
	if self, ok := self.(Less); ok {
		_, err := Expect(self.Left, envm, envp, pat.StdNatural)
		if err == nil {
			_, err := Expect(self.Right, envm, envp, pat.StdNatural)
			if err == nil {
				return pat.StdBoolean, nil
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Greater); ok {
		_, err := Expect(self.Left, envm, envp, pat.StdNatural)
		if err == nil {
			_, err := Expect(self.Right, envm, envp, pat.StdNatural)
			if err == nil {
				return pat.StdBoolean, nil
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Add); ok {
		_, err := Expect(self.Left, envm, envp, pat.StdNatural)
		if err == nil {
			_, err := Expect(self.Right, envm, envp, pat.StdNatural)
			if err == nil {
				return pat.StdNatural, nil
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Sub); ok {
		_, err := Expect(self.Left, envm, envp, pat.StdNatural)
		if err == nil {
			_, err := Expect(self.Right, envm, envp, pat.StdNatural)
			if err == nil {
				return pat.StdNatural, nil
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Mul); ok {
		_, err := Expect(self.Left, envm, envp, pat.StdNatural)
		if err == nil {
			_, err := Expect(self.Right, envm, envp, pat.StdNatural)
			if err == nil {
				return pat.StdNatural, nil
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Div); ok {
		_, err := Expect(self.Left, envm, envp, pat.StdNatural)
		if err == nil {
			_, err := Expect(self.Right, envm, envp, pat.StdNatural)
			if err == nil {
				return pat.StdNatural, nil
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Native); ok {
		return self.Pattern, nil
	}
	panic(reflect.TypeOf(self))
}

// Determine if the given expression is pure
// in the provided environment.
// ---
// An expression is pretty much always pure,
// unless it is an application of an impure
// macro. See [Macro.Impure].
//
// If an error occurs, it is returned instead.
func Impure(self Expression, envm env.Environment[*Macro], envp env.Environment[pat.Pattern]) (bool, error) {
	if _, ok := self.(Literal); ok {
		return false, nil
	}
	if self, ok := self.(Snippet); ok {
		for _, segment := range self.Children {
			impure, err := Impure(segment, envm, envp)
			if err == nil && !impure {
				continue
			}
			return impure, err
		}
		return false, nil
	}
	if self, ok := self.(Call); ok {
		for _, argument := range self.Arguments {
			impure, err := Impure(argument, envm, envp)
			if err == nil && !impure {
				continue
			}
			return impure, err
		}
		macro, _ := envm.Traverse(self.Identifier)
		return macro.Impure, nil
	}
	if self, ok := self.(Jump); ok {
		for _, argument := range self.Arguments {
			impure, err := Impure(argument, envm, envp)
			if err == nil && !impure {
				continue
			}
			return impure, err
		}
		macro, _ := envm.Traverse(self.Identifier)
		return macro.Impure, nil
	}
	if self, ok := self.(Switch); ok {
		impure, err := Impure(self.Source, envm, envp)
		if err == nil && !impure {
			impure, err := Impure(self.Otherwise, envm, envp)
			if err == nil && !impure {
				for _, option := range self.Branches {
					impure, err := Impure(option.Body, env.Environment[*Macro]{
						Root:   envm.Root,
						Parent: &envm,
						Entries: func() env.Layer[*Macro] {
							buffer := env.Layer[*Macro]{}
							for _, binding := range option.Grammar.Bindings() {
								buffer[binding.Name] = &Macro{
									Identifier: binding.Name,
									Pattern:    binding.Pattern,
								}
							}
							return buffer
						}(),
					}, env.Environment[pat.Pattern]{
						Root:    envp.Root,
						Parent:  &envp,
						Entries: env.Layer[pat.Pattern]{},
					})
					if err == nil && !impure {
						continue
					}
					return impure, err
				}
				return false, nil
			}
			return impure, err
		}
		return impure, err
	}
	if self, ok := self.(Where); ok {
		for _, binding := range self.Bindings {
			impure, err := Impure(binding.Expression, envm, envp)
			if err == nil {
				if impure {
					return true, nil
				}
				continue
			}
			return false, err
		}
		return Impure(self.Body, env.Environment[*Macro]{
			Root:   envm.Root,
			Parent: &envm,
			Entries: func() env.Layer[*Macro] {
				buffer := env.Layer[*Macro]{}
				for _, binding := range self.Bindings {
					buffer[binding.Identifier] = &Macro{
						Identifier: binding.Identifier,
						Pattern:    pat.StdNever,
					}
					continue
				}
				return buffer
			}(),
		}, env.Environment[pat.Pattern]{
			Root:    envp.Root,
			Parent:  &envp,
			Entries: env.Layer[pat.Pattern]{},
		})
	}
	if self, ok := self.(If); ok {
		impure, err := Impure(self.Condition, envm, envp)
		if err == nil && !impure {
			impure, err := Impure(self.Body, envm, envp)
			if err == nil && !impure {
				return Impure(self.Otherwise, envm, envp)
			}
			return impure, err
		}
		return impure, err
	}
	if self, ok := self.(Compare); ok {
		impure, err := Impure(self.Left, envm, envp)
		if err == nil && !impure {
			return Impure(self.Right, envm, envp)
		}
		return impure, err
	}
	if self, ok := self.(And); ok {
		impure, err := Impure(self.Left, envm, envp)
		if err == nil && !impure {
			return Impure(self.Right, envm, envp)
		}
		return impure, err
	}
	if self, ok := self.(Or); ok {
		impure, err := Impure(self.Left, envm, envp)
		if err == nil && !impure {
			return Impure(self.Right, envm, envp)
		}
		return impure, err
	}
	if self, ok := self.(Add); ok {
		impure, err := Impure(self.Left, envm, envp)
		if err == nil && !impure {
			return Impure(self.Right, envm, envp)
		}
		return impure, err
	}
	if self, ok := self.(Sub); ok {
		impure, err := Impure(self.Left, envm, envp)
		if err == nil && !impure {
			return Impure(self.Right, envm, envp)
		}
		return impure, err
	}
	if self, ok := self.(Mul); ok {
		impure, err := Impure(self.Left, envm, envp)
		if err == nil && !impure {
			return Impure(self.Right, envm, envp)
		}
		return impure, err
	}
	if self, ok := self.(Div); ok {
		impure, err := Impure(self.Left, envm, envp)
		if err == nil && !impure {
			return Impure(self.Right, envm, envp)
		}
		return impure, err
	}
	if self, ok := self.(Less); ok {
		impure, err := Impure(self.Left, envm, envp)
		if err == nil && !impure {
			return Impure(self.Right, envm, envp)
		}
		return impure, err
	}
	if self, ok := self.(Greater); ok {
		impure, err := Impure(self.Left, envm, envp)
		if err == nil && !impure {
			return Impure(self.Right, envm, envp)
		}
		return impure, err
	}
	if self, ok := self.(Satisfies); ok {
		return Impure(self.Expression, envm, envp)
	}
	if self, ok := self.(Not); ok {
		return Impure(self.Expression, envm, envp)
	}
	if self, ok := self.(Raise); ok {
		return Impure(self.Expression, envm, envp)
	}
	if self, ok := self.(Native); ok {
		return self.Impure, nil
	}
	panic(reflect.TypeOf(self))
}

// Optimize all tail-call nodes in
// the given expression.
// ---
func Tail(self Expression, envm env.Environment[*Macro]) Expression {
	if self, ok := self.(Call); ok {
		return Jump{
			Identifier: self.Identifier,
			Arguments:  self.Arguments,
			Excerpt:    self.Excerpt,
		}
	}
	if self, ok := self.(Switch); ok {
		var buffer []Case
		for _, branch := range self.Branches {
			body := Tail(branch.Body, env.Environment[*Macro]{
				Root:   envm.Root,
				Parent: &envm,
				Entries: func() env.Layer[*Macro] {
					buffer := env.Layer[*Macro]{}
					for _, binding := range branch.Grammar.Bindings() {
						buffer[binding.Name] = &Macro{
							Identifier: binding.Name,
							Pattern:    binding.Pattern,
						}
					}
					return buffer
				}(),
			})
			buffer = append(buffer, Case{
				Body:    body,
				Grammar: branch.Grammar,
			})
		}
		return Switch{
			Source:   self.Source,
			Branches: buffer,
			Otherwise: Tail(self.Otherwise, env.Environment[*Macro]{
				Root:    envm.Root,
				Parent:  &envm,
				Entries: env.Layer[*Macro]{},
			}),
			Excerpt: self.Excerpt,
		}
	}
	if self, ok := self.(Where); ok {
		return Where{
			Bindings: self.Bindings,
			Body: Tail(self.Body, env.Environment[*Macro]{
				Root:   envm.Root,
				Parent: &envm,
				Entries: func() env.Layer[*Macro] {
					buffer := env.Layer[*Macro]{}
					for _, binding := range self.Bindings {
						buffer[binding.Identifier] = &Macro{
							Identifier: binding.Identifier,
							Pattern:    pat.StdNever,
						}
						continue
					}
					return buffer
				}(),
			}),
			Excerpt: self.Excerpt,
		}
	}
	if self, ok := self.(If); ok {
		return If{
			Condition: self.Condition,
			Body: Tail(self.Body, env.Environment[*Macro]{
				Root:    envm.Root,
				Parent:  &envm,
				Entries: env.Layer[*Macro]{},
			}),
			Otherwise: Tail(self.Otherwise, env.Environment[*Macro]{
				Root:    envm.Root,
				Parent:  &envm,
				Entries: env.Layer[*Macro]{},
			}),
			Excerpt: self.Excerpt,
		}
	}
	return self
}

// Analyze the given expression in
// the provided environment.
// ---
// Determines the implications that the
// expression has in the header of a
// conditional expression.
//
// If an error occurs, it is returned instead.
func Analyze(self Expression, envm env.Environment[*Macro], envp env.Environment[pat.Pattern]) (Implication, error) {
	if self, ok := self.(Compare); ok {
		acommutatively := func(left Expression, right Expression) (Implication, error) {
			if expression, ok := left.(Call); ok {
				if literal, ok := IsLiteral(right); ok {
					macro, _ := envm.Traverse(expression.Identifier)
					constant := len(expression.Arguments) == 0 && !macro.Impure
					if constant {
						return &ImpFact{
							identifier: expression.Identifier,
							pattern:    pat.Literal(literal),
						}, nil
					}
					return nil, nil
				}
				return nil, nil
			}
			return nil, nil
		}
		left, err := acommutatively(self.Left, self.Right)
		if err == nil {
			if left == nil {
				right, err := acommutatively(self.Right, self.Left)
				if err == nil {
					if right == nil {
						return &ImpTop{}, nil
					}
					return right, nil
				}
				return nil, err
			}
			return left, nil
		}
		return nil, err
	}
	if self, ok := self.(Satisfies); ok {
		if expression, ok := self.Expression.(Call); ok {
			macro, _ := envm.Traverse(expression.Identifier)
			constant := len(expression.Arguments) == 0 && !macro.Impure
			if constant {
				return &ImpFact{
					identifier: expression.Identifier,
					pattern:    self.Pattern,
				}, nil
			}
			return &ImpTop{}, nil
		}
		return &ImpTop{}, nil
	}
	if self, ok := self.(And); ok {
		left, err := Analyze(self.Left, envm, envp)
		if err == nil {
			right, err := Analyze(self.Right, envm, envp)
			if err == nil {
				return &ImpAnd{
					left:  left,
					right: right,
				}, nil
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Or); ok {
		left, err := Analyze(self.Left, envm, envp)
		if err == nil {
			right, err := Analyze(self.Right, envm, envp)
			if err == nil {
				return &ImpOr{
					left:  left,
					right: right,
				}, nil
			}
			return nil, err
		}
		return nil, err
	}
	if self, ok := self.(Not); ok {
		implication, err := Analyze(self.Expression, envm, envp)
		if err == nil {
			return &ImpNot{
				imp: implication,
			}, nil
		}
		return nil, err
	}
	return &ImpTop{}, nil
}

// This is the prime place for future
// constant folding, just like what we
// had in the earliest versions of
// circumscribe.
// ---
func IsLiteral(expression Expression) (string, bool) {
	if self, ok := expression.(Snippet); ok {
		var buffer strings.Builder
		for _, segment := range self.Children {
			if literal, ok := IsLiteral(segment); ok {
				buffer.WriteString(literal)
				continue
			}
			return "No, you stink!", false
		}
		return buffer.String(), true
	}
	if self, ok := expression.(Literal); ok {
		return self.Literal, true
	}
	return "You stink! Ewww!", false
}
