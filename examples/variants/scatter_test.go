package main

import "testing"

// TODO(variants): test the scatter page's endpoints here, one test per
// mode it wires, as line_test.go does for the line page.

func TestScatterPage(t *testing.T) { testPage(t, &scatterPage) }
