package main

import "testing"

// TODO(variants): test the annotations page's endpoints here, one test
// per mode it wires, as line_test.go does for the line page.

func TestAnnotationsPage(t *testing.T) { testPage(t, &annotationsPage) }
