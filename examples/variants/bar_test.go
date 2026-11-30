package main

import "testing"

// TODO(variants): test the bar page's endpoints here, one test per mode
// it wires, as line_test.go does for the line page.

func TestBarPage(t *testing.T) { testPage(t, &barPage) }
