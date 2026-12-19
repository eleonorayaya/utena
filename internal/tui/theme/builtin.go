package theme

import "github.com/eleonorayaya/utena/internal/config"

// builtin holds the only colour literals of the TUI: the defaults used when a theme file does not pass a role.
// Light is Sylveon, dark is Moonblast, as in the design.
var builtin = map[Role]config.ThemeColor{
	RoleBg:            {Light: "#fbeef6", Dark: "#1a1e28"},
	RoleBgRaised:      {Light: "#f6e1ec", Dark: "#222732"},
	RoleTextStrong:    {Light: "#3a1220", Dark: "#d3d5e6"},
	RoleText:          {Light: "#5a2a3a", Dark: "#a6accd"},
	RoleTextSecondary: {Light: "#7d4a52", Dark: "#8a90ac"},
	RoleTextMuted:     {Light: "#7d4a52", Dark: "#8a90ac"},
	RoleTextFaint:     {Light: "#a07a80", Dark: "#676c83"},
	RoleBrand:         {Light: "#a80848", Dark: "#fcc5e9"},
	RoleOnBrand:       {Light: "#fbeef6", Dark: "#1a1e28"},
	RoleNeeds:         {Light: "#a80848", Dark: "#fcc5e9"},
	RoleNew:           {Light: "#a80848", Dark: "#fcc5e9"},
	RoleMark:          {Light: "#681898", Dark: "#add7ff"},
	RoleDone:          {Light: "#2e8058", Dark: "#5de4c7"},
	RoleProgress:      {Light: "#6068b8", Dark: "#89ddff"},
	RoleWorking:       {Light: "#2e8058", Dark: "#5de4c7"},
	RoleBlocked:       {Light: "#c42a2a", Dark: "#d0679d"},
	RoleSentBack:      {Light: "#a85a14", Dark: "#fffac2"},
	RoleExternal:      {Light: "#681898", Dark: "#add7ff"},
	RoleLink:          {Light: "#6068b8", Dark: "#89ddff"},
	RoleCode:          {Light: "#a80848", Dark: "#add7ff"},
	RoleHeading:       {Light: "#a80848", Dark: "#fcc5e9"},
	RoleAdded:         {Light: "#2e8058", Dark: "#5de4c7"},
	RoleRemoved:       {Light: "#c42a2a", Dark: "#d0679d"},
	RoleModified:      {Light: "#a85a14", Dark: "#fffac2"},
	RoleError:         {Light: "#c42a2a", Dark: "#d0679d"},
	RoleOnError:       {Light: "#fbeef6", Dark: "#1a1e28"},
	RoleCursor:        {Light: "#a80848", Dark: "#ffffff"},
	RoleLineNumber:    {Light: "#7d5560", Dark: "#9096b2"},
	RoleSynString:     {Light: "#8f4e0c", Dark: "#fffac2"},
	RoleSynNumber:     {Light: "#7e3fb4", Dark: "#fcc5e9"},
	RoleSynType:       {Light: "#0c6d75", Dark: "#e4f0fb"},
	RoleDiffHunk:      {Light: "#e8e2f5", Dark: "#1f2a44"},
	RoleBgSelected:    {Light: "#efc3d9", Dark: "#3b4258"},
}
