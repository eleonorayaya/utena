package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPrintTable_PadsToTheWidestCellAndLeavesTheLastColumnAlone(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer

	printTable(&out, []string{"NAME", "STATE", "TITLE"}, [][]string{
		{"a", "running", "A title with  spaces"},
		{"long-name", "-", "x"},
	})

	assert.Equal(t, "NAME       STATE    TITLE\na          running  A title with  spaces\nlong-name  -        x\n", out.String())
}

func TestPrintTable_PrintsNothingForNoRows(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer

	printTable(&out, []string{"NAME"}, nil)

	assert.Empty(t, out.String())
}

func TestPrintJSON_IsOneCompactLineAndLeavesAngleBracketsAndAmpersandsAlone(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer

	printJSON(&out, map[string]any{"urls": []string{"a&b<c>"}})

	assert.Equal(t, "{\"urls\":[\"a&b<c>\"]}\n", out.String())
}
