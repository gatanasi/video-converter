package conversion

// mediaTypes has an entry for every format that videos can be converted to. The name of a
// format is also the file extension of its videos.
var mediaTypes = map[string]string{
	"mov": "video/quicktime",
	"mp4": "video/mp4",
}

// MediaType returns the media type of a target format, or false if there is no such format.
func MediaType(format string) (mediaType string, ok bool) {
	mediaType, ok = mediaTypes[format]
	return mediaType, ok
}
