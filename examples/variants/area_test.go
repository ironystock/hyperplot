package main

import "testing"

// TODO(variants): test the area page's endpoints here, one test per mode
// it wires, as line_test.go does for the line page.

func TestAreaPage(t *testing.T) { testPage(t, &areaPage) }
