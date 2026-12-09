package main

import "time"

// tuiWaitsLegend is the sentence the TUI no longer prints anywhere: a blocker is shown by name
// (⊘) or by its wait text (⧖), never by this.
const time2h = 2 * time.Hour

const tuiWaitsLegend = "waits on the item above"
