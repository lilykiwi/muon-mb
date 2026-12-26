package stats

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

// a tiny reader for just the parts of python's pickle format that tauon writes.
// it never runs anything from the file, and anything unexpected is an error.

type object struct { // a python object, like tauon's StarRecord
	class string
	state map[any]any
}

type global string // a python class name

type mark struct{}

func unpickle(data []byte) (result any, err error) {
	defer func() { // a broken file must not take muon down
		if r := recover(); r != nil {
			err = fmt.Errorf("bad pickle: %v", r)
		}
	}()

	r := bytes.NewReader(data)
	var stack []any
	memo := []any{}

	read := func(n int) []byte {
		if n < 0 || n > r.Len() {
			panic("file is cut off")
		}
		b := make([]byte, n)
		io.ReadFull(r, b)
		return b
	}
	push := func(v any) { stack = append(stack, v) }
	pop := func() any {
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return v
	}
	text := func(n int) string { return strings.ToValidUTF8(string(read(n)), "\uFFFD") }

	for {
		op, err := r.ReadByte()
		if err != nil {
			return nil, errors.New("bad pickle: file is cut off")
		}
		switch op {
		case 0x80: // protocol version
			read(1)
		case 0x95: // frame length
			read(8)
		case '.': // stop
			return pop(), nil
		case '}':
			push(map[any]any{})
		case ')':
			push([0]any{})
		case '(':
			push(mark{})
		case 0x94: // memoize
			memo = append(memo, stack[len(stack)-1])
		case 'h':
			push(memo[read(1)[0]])
		case 'j':
			push(memo[binary.LittleEndian.Uint32(read(4))])
		case 0x8c: // short string
			push(text(int(read(1)[0])))
		case 'X': // long string
			push(text(int(binary.LittleEndian.Uint32(read(4)))))
		case 'K':
			push(float64(read(1)[0]))
		case 'M':
			push(float64(binary.LittleEndian.Uint16(read(2))))
		case 'J':
			push(float64(int32(binary.LittleEndian.Uint32(read(4)))))
		case 0x8a: // big int
			b := read(int(read(1)[0]))
			var n float64
			for i := len(b) - 1; i >= 0; i-- {
				n = n*256 + float64(b[i])
			}
			if len(b) > 0 && b[len(b)-1]&0x80 != 0 {
				n -= math.Pow(256, float64(len(b)))
			}
			push(n)
		case 'G':
			push(math.Float64frombits(binary.BigEndian.Uint64(read(8))))
		case 0x88:
			push(true)
		case 0x89:
			push(false)
		case 'N':
			push(nil)
		case 0x85:
			a := pop()
			push([1]any{a})
		case 0x86:
			b, a := pop(), pop()
			push([2]any{a, b})
		case 0x87:
			c, b, a := pop(), pop(), pop()
			push([3]any{a, b, c})
		case 0x93: // class name
			name, module := pop().(string), pop().(string)
			push(global(module + "." + name))
		case 0x81: // new object
			pop() // constructor args, always empty here
			push(&object{class: string(pop().(global))})
		case 'b': // set the object's fields
			state := pop().(map[any]any)
			stack[len(stack)-1].(*object).state = state
		case 's':
			v, k := pop(), pop()
			stack[len(stack)-1].(map[any]any)[k] = v
		case 'u':
			i := len(stack) - 1
			for stack[i] != (mark{}) {
				i--
			}
			dict := stack[i-1].(map[any]any)
			for j := i + 1; j+1 < len(stack); j += 2 {
				dict[stack[j]] = stack[j+1]
			}
			stack = stack[:i]
		default:
			return nil, fmt.Errorf("bad pickle: unknown opcode 0x%02x", op)
		}
	}
}
