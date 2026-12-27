package ast

import (
	"circumscribe/env"
	"circumscribe/pat"
	"circumscribe/source"
	"fmt"
)

type Parameter struct {
	Name    string
	Pattern pat.Pattern
}

type Macro struct {
	Identifier string
	Body       Expression
	Parameters []Parameter
	Pattern    pat.Pattern
	Impure     bool
	Excerpt    *source.Excerpt
}

func (self *Macro) Evaluate(rootm env.Environment[*Macro], rootp env.Environment[pat.Pattern], args []string, recursion int) (string, error) {
	if recursion < rlimit {
		body, envm, envp := self.Body, env.Environment[*Macro]{
			Parent: &rootm,
			Root:   &rootm,
			Entries: func() env.Layer[*Macro] {
				buffer := env.Layer[*Macro]{}
				for n, param := range self.Parameters {
					buffer[param.Name] = &Macro{
						Identifier: param.Name,
						Body: Literal{
							Literal: args[n],
							Excerpt: nil,
						},
						Parameters: []Parameter{},
						Pattern:    pat.Literal(args[n]),
						Impure:     true,
						Excerpt:    nil,
					}
				}
				return buffer
			}(),
		}, env.Environment[pat.Pattern]{
			Parent:  &rootp,
			Root:    &rootp,
			Entries: env.Layer[pat.Pattern]{},
		}
		for {
			snippet, bounce, err := Evaluate(body, envm, envp, recursion+1)
			if bounce != nil {
				body, envm, envp = bounce.Delegate.Body, env.Environment[*Macro]{
					Root:   &rootm,
					Parent: &rootm,
					Entries: func() env.Layer[*Macro] {
						buffer := env.Layer[*Macro]{}
						for n, parameter := range bounce.Delegate.Parameters {
							buffer[parameter.Name] = &Macro{
								Identifier: parameter.Name,
								Body: Literal{
									Literal: bounce.Arguments[n],
									Excerpt: nil,
								},
								Parameters: []Parameter{},
								Pattern:    pat.Literal(bounce.Arguments[n]),
								Impure:     true,
								Excerpt:    nil,
							}
						}
						return buffer
					}(),
				}, env.Environment[pat.Pattern]{
					Parent:  &rootp,
					Root:    &rootp,
					Entries: env.Layer[pat.Pattern]{},
				}
				continue
			}
			return snippet, err
		}
	}
	return "", fmt.Errorf("Encountered an extensively deep recursion chain (>=%d)", rlimit)
}
