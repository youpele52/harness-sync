package markdown

// ParsePortable uses the same conservative cross-version validation as Parse.
// Rejection does not imply that an upstream harness rejects the document.
func ParsePortable(data []byte) (Document, error) {
	return Parse(data)
}
