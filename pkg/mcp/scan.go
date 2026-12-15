package mcp

// verdict is the body scan's answer.
type verdict int

const (
	scanOK         verdict = iota
	scanTooComplex         // over maxValues values or deeper than maxDepth
	scanTrailing           // a byte other than whitespace after the first value
)

// scan counts a body's JSON values and its deepest level in one pass that
// allocates nothing, by the design's "Body shape" rules, whatever the syntax:
// a value is each object, array, string not in a key's place, and run of
// other bytes; depth counts objects and arrays; a closer with no open level
// closes nothing. It stops at the first answer: more than maxValues values or
// a level deeper than maxDepth is scanTooComplex, and a byte other than
// whitespace after the first value is scanTrailing. A body under both caps
// that is not valid JSON is scanOK; the SDK refuses it.
//
// body is at most maxBodyBytes long, so the levels it opens fit in objects.
func scan(body []byte, maxValues, maxDepth int) (values, depth int, v verdict) {
	var objects [maxBodyBytes / 64]uint64 // bit l-1 set: open level l is an object
	level := 0
	var last byte // the last of {}[],: read; a closer is read at the level it returns to
	inString, escaped, inRun, closed := false, false, false, false
	for _, b := range body {
		if inString {
			switch {
			case escaped:
				escaped = false
			case b == '\\':
				escaped = true
			case b == '"':
				inString = false
				closed = level == 0
			}
			continue
		}
		if inRun {
			if !isSpace(b) && !isStructural(b) && b != '"' {
				continue
			}
			inRun = false
			closed = level == 0
		}
		if isSpace(b) {
			continue
		}
		if closed {
			return values, depth, scanTrailing
		}
		switch b {
		case '"':
			inString = true
			key := level > 0 && objects[(level-1)/64]&(1<<((level-1)%64)) != 0 && (last == '{' || last == ',')
			if !key {
				values++
			}
		case '{', '[':
			values++
			level++
			if level > len(objects)*64 {
				return values, max(depth, level), scanTooComplex
			}
			depth = max(depth, level)
			bit := uint64(1) << ((level - 1) % 64)
			if b == '{' {
				objects[(level-1)/64] |= bit
			} else {
				objects[(level-1)/64] &^= bit
			}
			last = b
		case '}', ']':
			if level > 0 {
				level--
				closed = level == 0
			}
			last = b
		case ',', ':':
			last = b
		default:
			values++
			inRun = true
		}
		if values > maxValues || depth > maxDepth {
			return values, depth, scanTooComplex
		}
	}
	return values, depth, scanOK
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }

func isStructural(b byte) bool {
	return b == '{' || b == '}' || b == '[' || b == ']' || b == ',' || b == ':'
}

// firstByte is body's first byte that is not JSON whitespace, or 0.
func firstByte(body []byte) byte {
	for _, b := range body {
		if !isSpace(b) {
			return b
		}
	}
	return 0
}
