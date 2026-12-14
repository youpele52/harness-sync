package plan

import "regexp"

var portableName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
