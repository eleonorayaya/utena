package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestLastVisitRoundTripsAndToleratesMissingOrBadFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "last-visit")
	assert.True(t, readLastVisit(path).IsZero(), "no file yet")
	when := time.Date(2026, 12, 13, 22, 40, 0, 0, time.UTC)
	writeLastVisit(path, when)
	assert.True(t, readLastVisit(path).Equal(when))
	assert.True(t, readLastVisit("").IsZero())
	writeLastVisit("", when)
}
