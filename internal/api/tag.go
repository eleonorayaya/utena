package api

import (
	"fmt"
	"regexp"
	"strings"
)

const ProjectLabelPrefix = "project:"

var (
	tagPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]{0,62}$`)

	ItemIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

const (
	ReservedLabelPrefix = "utena:"
	ApproverLabelPrefix = ReservedLabelPrefix + "approver:"
	DoneLabel           = ReservedLabelPrefix + "done"
	ApproverNone        = "none"
)

func ValidateTag(tag string) error {
	if !tagPattern.MatchString(tag) {
		return fmt.Errorf("tag %q must match %s", tag, tagPattern)
	}
	if strings.HasPrefix(tag, ProjectLabelPrefix) {
		return fmt.Errorf("tag %q must not start with %s", tag, ProjectLabelPrefix)
	}
	if strings.HasPrefix(tag, ReservedLabelPrefix) {
		return fmt.Errorf("tag %q must not start with %s", tag, ReservedLabelPrefix)
	}
	return nil
}

func ValidateItemID(id string) error {
	if !ItemIDPattern.MatchString(id) {
		return fmt.Errorf("ID %q must match %s", id, ItemIDPattern)
	}
	return nil
}
