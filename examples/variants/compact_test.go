package main

import "testing"

// TODO(variants): test the compact page's endpoints here, one test per
// mode it wires, as line_test.go does for the line page.

func TestCompactPage(t *testing.T) { testPage(t, &compactPage) }
