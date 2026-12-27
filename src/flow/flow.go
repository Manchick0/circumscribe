package flow

import (
	"circumscribe/ast"
	"circumscribe/env"
	"circumscribe/pat"
	"circumscribe/source"
	"fmt"
	"reflect"
	"slices"
)

type Vertex struct {
	Macro *ast.Macro
	Edges []*Vertex
}

type SCC struct {
	Cluster   []*ast.Macro
	Recursive bool
}

func Compile(self SCC, rootm env.Environment[*ast.Macro], rootp env.Environment[pat.Pattern]) error {
	for _, macro := range self.Cluster {
		impure, err := ast.Impure(macro.Body, env.Environment[*ast.Macro]{
			Root:   &rootm,
			Parent: &rootm,
			Entries: func() env.Layer[*ast.Macro] {
				buffer := env.Layer[*ast.Macro]{}
				for _, parameter := range macro.Parameters {
					buffer[parameter.Name] = &ast.Macro{
						Identifier: parameter.Name,
						Pattern:    parameter.Pattern,
					}
					continue
				}
				return buffer
			}(),
		}, env.Environment[pat.Pattern]{
			Root:    &rootp,
			Parent:  &rootp,
			Entries: env.Layer[pat.Pattern]{},
		})
		if err == nil {
			if impure {
				for _, macro := range self.Cluster {
					macro.Impure = true
				}
				break
			}
			continue
		}
		return err
	}
	if self.Recursive {
		for _, macro := range self.Cluster {
			if macro.Pattern == nil {
				return source.Diagnostic{
					Message: "A recursive function must have its pattern annotated",
					Excerpt: macro.Excerpt,
				}
			}
		}
	}
	for _, macro := range self.Cluster {
		inferred, err := ast.Expect(macro.Body, env.Environment[*ast.Macro]{
			Root:   &rootm,
			Parent: &rootm,
			Entries: func() env.Layer[*ast.Macro] {
				buffer := env.Layer[*ast.Macro]{}
				for _, parameter := range macro.Parameters {
					buffer[parameter.Name] = &ast.Macro{
						Identifier: parameter.Name,
						Pattern:    parameter.Pattern,
					}
					continue
				}
				return buffer
			}(),
		}, env.Environment[pat.Pattern]{
			Root:    &rootp,
			Parent:  &rootp,
			Entries: env.Layer[pat.Pattern]{},
		}, macro.Pattern)
		if err == nil {
			if macro.Pattern == nil {
				macro.Pattern = inferred
			}
			continue
		}
		return err
	}
	for _, macro := range self.Cluster {
		macro.Body = ast.Tail(macro.Body, env.Environment[*ast.Macro]{
			Root:   &rootm,
			Parent: &rootm,
			Entries: func() env.Layer[*ast.Macro] {
				buffer := env.Layer[*ast.Macro]{}
				for _, parameter := range macro.Parameters {
					buffer[parameter.Name] = &ast.Macro{
						Identifier: parameter.Name,
						Pattern:    parameter.Pattern,
					}
					continue
				}
				return buffer
			}(),
		})
	}
	return nil
}

func Tarjan(graph []*Vertex) []SCC {
	type Annotation struct {
		Identifier int
		LowLink    int
	}
	dictionary := map[*Vertex]*Annotation{}
	buffer := []SCC{}
	stack := []*Vertex{}
	var connect func(*Vertex)
	connect = func(vertex *Vertex) {
		dictionary[vertex] = &Annotation{
			Identifier: len(dictionary),
			LowLink:    len(dictionary),
		}
		v := dictionary[vertex]
		stack = append(stack, vertex)
		for _, edge := range vertex.Edges {
			if _, ok := dictionary[edge]; !ok {
				connect(edge)
				w := dictionary[edge]
				v.LowLink = min(v.LowLink, w.LowLink)
				continue
			}
			if slices.Contains(stack, edge) {
				w := dictionary[edge]
				v.LowLink = min(v.LowLink, w.Identifier)
			}
		}
		if v.Identifier == v.LowLink {
			ssc := SCC{
				Cluster:   []*ast.Macro{},
				Recursive: false,
			}
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				ssc.Cluster = append(ssc.Cluster, w.Macro)
				if vertex != w {
					continue
				}
				ssc.Recursive = len(ssc.Cluster) > 1 || slices.Contains(vertex.Edges, vertex)
				buffer = append(buffer, ssc)
				return
			}
		}
	}
	for _, vertex := range graph {
		if _, ok := dictionary[vertex]; !ok {
			connect(vertex)
		}
	}
	return buffer
}

func Graph(root env.Environment[*ast.Macro]) ([]*Vertex, error) {
	dictionary := map[*ast.Macro]*Vertex{}
	// Get the graph vertex for
	// the given macro, or create
	// one if absent.
	// ---
	vertex := func(self *ast.Macro) *Vertex {
		if vertex, ok := dictionary[self]; ok {
			return vertex
		}
		dictionary[self] = &Vertex{
			Macro: self,
			Edges: []*Vertex{},
		}
		return dictionary[self]
	}
	var step func(ast.Expression, *Vertex, env.Environment[*ast.Macro]) error
	step = func(self ast.Expression, from *Vertex, environment env.Environment[*ast.Macro]) error {
		if _, ok := self.(ast.Literal); ok {
			return nil
		}
		if self, ok := self.(ast.Snippet); ok {
			for _, segment := range self.Children {
				err := step(segment, from, environment)
				if err == nil {
					continue
				}
				return err
			}
			return nil
		}
		if self, ok := self.(ast.Call); ok {
			if m, ok := environment.Traverse(self.Identifier); ok {
				for _, argument := range self.Arguments {
					err := step(argument, from, environment)
					if err == nil {
						continue
					}
					return err
				}
				// Ensure the macro is identical
				// to the one reachable from the
				// root environment (if any), such
				// that we ignore transitions to
				// local macros.
				// ---
				if n, ok := root.Traverse(self.Identifier); ok && m == n {
					// Append the callee's vertex
					// to the subject's one.
					// ---
					vertex := vertex(n)
					if slices.Contains(from.Edges, vertex) {
						// Do not append if already present.
						// ---
						return nil
					}
					from.Edges = append(from.Edges, vertex)
					return nil
				}
				// Otherwise, do nothing.
				// ---
				return nil
			}
			return source.Diagnostic{
				Message: fmt.Sprintf("Could not resolve identifier '%s'", self.Identifier),
				Excerpt: self.Excerpt,
			}
		}
		if self, ok := self.(ast.Jump); ok {
			if m, ok := environment.Traverse(self.Identifier); ok {
				for _, argument := range self.Arguments {
					err := step(argument, from, environment)
					if err == nil {
						continue
					}
					return err
				}
				if n, ok := root.Traverse(self.Identifier); ok && m == n {
					vertex := vertex(n)
					if slices.Contains(from.Edges, vertex) {
						return nil
					}
					from.Edges = append(from.Edges, vertex)
					return nil
				}
				return nil
			}
			return source.Diagnostic{
				Message: fmt.Sprintf("Could not resolve identifier '%s'", self.Identifier),
				Excerpt: self.Excerpt,
			}
		}
		if self, ok := self.(ast.Switch); ok {
			err := step(self.Source, from, environment)
			if err == nil {
				err := step(self.Otherwise, from, environment)
				if err == nil {
					for _, option := range self.Branches {
						err := step(option.Body, from, env.Environment[*ast.Macro]{
							Root:   environment.Root,
							Parent: &environment,
							Entries: func() env.Layer[*ast.Macro] {
								buffer := env.Layer[*ast.Macro]{}
								for _, binding := range option.Grammar.Bindings() {
									buffer[binding.Name] = &ast.Macro{
										Identifier: binding.Name,
										Pattern:    binding.Pattern,
									}
								}
								return buffer
							}(),
						})
						if err == nil {
							continue
						}
						return err
					}
					return nil
				}
				return err
			}
			return err
		}
		if self, ok := self.(ast.Where); ok {
			for _, binding := range self.Bindings {
				err := step(binding.Expression, from, environment)
				if err == nil {
					continue
				}
				return err
			}
			return step(self.Body, from, env.Environment[*ast.Macro]{
				Root:   environment.Root,
				Parent: &environment,
				Entries: func() env.Layer[*ast.Macro] {
					buffer := env.Layer[*ast.Macro]{}
					for _, binding := range self.Bindings {
						buffer[binding.Identifier] = &ast.Macro{
							Identifier: binding.Identifier,
							Pattern:    pat.StdNever,
						}
						continue
					}
					return buffer
				}(),
			})
		}
		if self, ok := self.(ast.If); ok {
			err := step(self.Condition, from, environment)
			if err == nil {
				err := step(self.Body, from, environment)
				if err == nil {
					return step(self.Otherwise, from, environment)
				}
				return err
			}
			return err
		}
		if self, ok := self.(ast.Compare); ok {
			err := step(self.Left, from, environment)
			if err == nil {
				return step(self.Right, from, environment)
			}
			return err
		}
		if self, ok := self.(ast.And); ok {
			err := step(self.Left, from, environment)
			if err == nil {
				return step(self.Right, from, environment)
			}
			return err
		}
		if self, ok := self.(ast.Or); ok {
			err := step(self.Left, from, environment)
			if err == nil {
				return step(self.Right, from, environment)
			}
			return err
		}
		if self, ok := self.(ast.Add); ok {
			err := step(self.Left, from, environment)
			if err == nil {
				return step(self.Right, from, environment)
			}
			return err
		}
		if self, ok := self.(ast.Sub); ok {
			err := step(self.Left, from, environment)
			if err == nil {
				return step(self.Right, from, environment)
			}
			return err
		}
		if self, ok := self.(ast.Mul); ok {
			err := step(self.Left, from, environment)
			if err == nil {
				return step(self.Right, from, environment)
			}
			return err
		}
		if self, ok := self.(ast.Div); ok {
			err := step(self.Left, from, environment)
			if err == nil {
				return step(self.Right, from, environment)
			}
			return err
		}
		if self, ok := self.(ast.Less); ok {
			err := step(self.Left, from, environment)
			if err == nil {
				return step(self.Right, from, environment)
			}
			return err
		}
		if self, ok := self.(ast.Greater); ok {
			err := step(self.Left, from, environment)
			if err == nil {
				return step(self.Right, from, environment)
			}
			return err
		}
		if self, ok := self.(ast.Satisfies); ok {
			return step(self.Expression, from, environment)
		}
		if self, ok := self.(ast.Not); ok {
			return step(self.Expression, from, environment)
		}
		if self, ok := self.(ast.Raise); ok {
			return step(self.Expression, from, environment)
		}
		if _, ok := self.(ast.Native); ok {
			return nil
		}
		panic(reflect.TypeOf(self))
	}
	var buffer []*Vertex
	for _, macro := range root.Flatten() {
		vertex := vertex(macro)
		err := step(macro.Body, vertex, env.Environment[*ast.Macro]{
			Root:   &root,
			Parent: &root,
			Entries: func() env.Layer[*ast.Macro] {
				buffer := env.Layer[*ast.Macro]{}
				for _, parameter := range macro.Parameters {
					buffer[parameter.Name] = &ast.Macro{
						Identifier: parameter.Name,
						Pattern:    parameter.Pattern,
					}
					continue
				}
				return buffer
			}(),
		})
		if err == nil {
			buffer = append(buffer, vertex)
			continue
		}
		return nil, err
	}
	return buffer, nil
}
