package theme

// Role is a colour role of the design (design-language.html, Tokens). A theme file names a role by the same
// string; every colour the TUI draws is one of these roles and nothing else.
type Role string

const (
	RoleBg            Role = "bg"
	RoleBgRaised      Role = "bg-raised"
	RoleTextStrong    Role = "text-strong"
	RoleText          Role = "text"
	RoleTextSecondary Role = "text-secondary"
	RoleTextMuted     Role = "text-muted"
	RoleTextFaint     Role = "text-faint"
	RoleBrand         Role = "brand"
	RoleOnBrand       Role = "on-brand"
	RoleNeeds         Role = "needs"
	RoleNew           Role = "new"
	RoleMark          Role = "mark"
	RoleDone          Role = "done"
	RoleProgress      Role = "progress"
	RoleWorking       Role = "working"
	RoleBlocked       Role = "blocked"
	RoleSentBack      Role = "sentback"
	RoleExternal      Role = "external"
	RoleLink          Role = "link"
	RoleCode          Role = "code"
	RoleHeading       Role = "heading"
	RoleAdded         Role = "added"
	RoleRemoved       Role = "removed"
	RoleModified      Role = "modified"
	RoleError         Role = "error"
	RoleOnError       Role = "on-error"
	RoleCursor        Role = "cursor"
	RoleLineNumber    Role = "line-number"
	RoleSynString     Role = "syn-string"
	RoleSynNumber     Role = "syn-number"
	RoleSynType       Role = "syn-type"
	RoleDiffHunk      Role = "diff-hunk"
	RoleBgSelected    Role = "bg-selected"
)

// Roles lists every role; config.ThemeTokens must accept each of them.
var Roles = []Role{
	RoleBg, RoleBgRaised, RoleTextStrong, RoleText, RoleTextSecondary, RoleTextMuted, RoleTextFaint,
	RoleBrand, RoleOnBrand, RoleNeeds, RoleNew, RoleMark,
	RoleDone, RoleProgress, RoleWorking, RoleBlocked, RoleSentBack, RoleExternal,
	RoleLink, RoleCode, RoleHeading, RoleAdded, RoleRemoved, RoleModified,
	RoleError, RoleOnError, RoleCursor,
	RoleLineNumber, RoleSynString, RoleSynNumber, RoleSynType, RoleDiffHunk, RoleBgSelected,
}

// fallbackRole is the role a missing role borrows from before the built-in default is used, so a theme that
// passes only a few tokens still looks consistent.
var fallbackRole = map[Role]Role{
	RoleBgRaised:      RoleBg,
	RoleTextStrong:    RoleText,
	RoleTextSecondary: RoleText,
	RoleTextMuted:     RoleTextSecondary,
	RoleTextFaint:     RoleTextMuted,
	RoleOnBrand:       RoleBg,
	RoleNeeds:         RoleBrand,
	RoleNew:           RoleBrand,
	RoleHeading:       RoleBrand,
	RoleWorking:       RoleDone,
	RoleProgress:      RoleLink,
	RoleExternal:      RoleMark,
	RoleOnError:       RoleBg,
	RoleCursor:        RoleBrand,
	RoleLineNumber:    RoleTextFaint,
	RoleSynString:     RoleModified,
	RoleSynNumber:     RoleCode,
	RoleSynType:       RoleLink,
	RoleDiffHunk:      RoleBgRaised,
}
