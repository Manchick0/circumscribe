package sgr

// #include <stdbool.h>
//
// #if defined(__linux__) || defined(__APPLE__)
//     #include <unistd.h>
// #elif defined(_WIN32)
//     #include <io.h>
// #endif
//
// bool c_isatty(int fd) {
//     #if defined(__linux__) || defined(__APPLE__)
//         return isatty(fd);
//     #elif defined(_WIN32)
//         return _isatty(fd);
//     #else
//         return 0;
//     #endif
// }
import "C"
import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

type Sequence [2][]uint8

var (
	Bold          = Sequence{{1}, {22}}
	Dim           = Sequence{{2}, {22}}
	Italic        = Sequence{{3}, {23}}
	Underline     = Sequence{{4}, {24}}
	Strikethrough = Sequence{{9}, {29}}
	Gray          = Sequence{{90}, {39}}
	Red           = Sequence{{91}, {39}}
	Green         = Sequence{{92}, {39}}
	Yellow        = Sequence{{93}, {39}}
	Blue          = Sequence{{94}, {39}}
	Magenta       = Sequence{{95}, {39}}
	Cyan          = Sequence{{96}, {39}}
	White         = Sequence{{97}, {39}}
	Dragonfruit   = Color(0xee80ff)
	Lemon         = Color(0xffe18d)
	Cranberry     = Color(0xff729d)
	Slate         = Color(0x454545)
)

func Color(color uint) Sequence {
	return Sequence{{38, 2, uint8(color >> 16 & 0xFF), uint8(color >> 8 & 0xFF), uint8(color & 0xFF)}, {39}}
}

func Join(seq ...Sequence) Sequence {
	var sequence Sequence
	for _, child := range seq {
		sequence[0] = append(sequence[0], child[0]...)
		sequence[1] = append(sequence[1], child[1]...)
	}
	slices.Reverse(sequence[1])
	return sequence
}

// Surround the given 'source' in the
// appropritate escape sequence.
// ---
func Escape(source string, seq Sequence) string {
	if Isatty(os.Stdout) {
		return fmt.Sprintf("%s%s%s", Select(seq[0]), source, Select(seq[1]))
	}
	return source
}

// Surround the given 'source' in the
// appropritate escape sequence, then
// write the sequence to the 'buffer'.
// ---
func Fescape(buffer io.Writer, source string, seq Sequence) (int, error) {
	if Isatty(os.Stdout) {
		return fmt.Fprintf(buffer, "%s%s%s", Select(seq[0]), source, Select(seq[1]))
	}
	return fmt.Fprint(buffer, source)
}

func Select(sequence []byte) string {
	var buffer strings.Builder
	buffer.WriteString("\033[")
	for n, child := range sequence {
		if n > 0 {
			buffer.WriteRune(';')
		}
		fmt.Fprintf(&buffer, "%d", child)
	}
	buffer.WriteRune('m')
	return buffer.String()
}

// Determine whether the given 'fd'
// is an interactible teletypewriter.
// ---
func Isatty(fd *os.File) bool {
	return bool(C.c_isatty(C.int(fd.Fd())))
}
