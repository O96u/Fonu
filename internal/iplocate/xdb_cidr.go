package iplocate

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/netip"
	"os"
	"unicode/utf8"
)

// GenerateXDBCIDRs enumerates XDB segment records, not individual addresses.
// Only ranges explicitly accepted by match enter the result. No partial result
// is returned on corruption, cancellation or resource exhaustion.
// Supports the pinned ip2region vector-index layout (structure 2 and 3).
func GenerateXDBCIDRs(ctx context.Context, path string, v6 bool, format string, match func(Region) bool) ([]netip.Prefix, error) {
	if !validFormat(format) || match == nil {
		return nil, fmt.Errorf("invalid XDB CIDR generator options")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return generateXDBCIDRs(ctx, f, info.Size(), v6, format, match)
}

const (
	xdbDataOffset = 256 + 256*256*8
	maxGeneratedCIDRs = 2000000
)

func generateXDBCIDRs(ctx context.Context, f io.ReaderAt, size int64, v6 bool, format string, match func(Region) bool) ([]netip.Prefix, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if size < xdbDataOffset || size > MaxImportBytes {
		return nil, fmt.Errorf("invalid XDB size")
	}
	var header [256]byte
	if _, err := f.ReadAt(header[:], 0); err != nil {
		return nil, err
	}
	version := binary.LittleEndian.Uint16(header[0:])
	indexPolicy := binary.LittleEndian.Uint16(header[2:])
	family := binary.LittleEndian.Uint16(header[16:])
	ptrBytes := binary.LittleEndian.Uint16(header[18:])
	if indexPolicy != 1 || (version != 2 && version != 3) ||
		(version == 2 && v6) ||
		(version == 3 && (ptrBytes != 4 || (v6 && family != 6) || (!v6 && family != 4))) {
		return nil, fmt.Errorf("unsupported XDB layout or address family")
	}
	start := int64(binary.LittleEndian.Uint32(header[8:]))
	end := int64(binary.LittleEndian.Uint32(header[12:]))
	width := 4
	if v6 {
		width = 16
	}
	stride := int64(2*width + 6)
	if start < xdbDataOffset || end < start || (end-start)%stride != 0 || end+stride > size {
		return nil, fmt.Errorf("invalid XDB segment bounds")
	}
	reader := bufio.NewReaderSize(io.NewSectionReader(f, start, end-start+stride), 64*1024)
	record := make([]byte, stride)
	var result []netip.Prefix
	var prev, first, last netip.Addr
	// Region strings are often shared by many records. Bound this cache.
	cache := make(map[uint64]bool)
	flush := func() error {
		if !first.IsValid() {
			return nil
		}
		var err error
		result, err = appendRangeCIDRs(result, first, last)
		first, last = netip.Addr{}, netip.Addr{}
		return err
	}
	for offset := start; offset <= end; offset += stride {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(reader, record); err != nil {
			return nil, err
		}
		lo, hi := xdbAddr(record[:width]), xdbAddr(record[width:2*width])
		if lo.Compare(hi) > 0 || (prev.IsValid() && prev.Compare(lo) >= 0) {
			return nil, fmt.Errorf("unordered or overlapping XDB segments at %d", offset)
		}
		prev = hi
		n := int(binary.LittleEndian.Uint16(record[2*width:]))
		p := int64(binary.LittleEndian.Uint32(record[2*width+2:]))
		accepted := false
		if n != 0 {
			if p < xdbDataOffset || p+int64(n) > start {
				return nil, fmt.Errorf("invalid XDB region pointer at %d", offset)
			}
			key := uint64(p)<<16 | uint64(n)
			var found bool
			accepted, found = cache[key]
			if !found {
				data := make([]byte, n)
				if _, err := f.ReadAt(data, p); err != nil {
					return nil, err
				}
				if !utf8.Valid(data) {
					return nil, fmt.Errorf("invalid XDB region encoding")
				}
				accepted = match(regionFromFormat(string(data), format))
				if len(cache) >= 8192 {
					clear(cache)
				}
				cache[key] = accepted
			}
		}
		if !accepted {
			if err := flush(); err != nil {
				return nil, err
			}
			continue
		}
		if first.IsValid() && last.Next() == lo {
			last = hi
			continue
		}
		if err := flush(); err != nil {
			return nil, err
		}
		first, last = lo, hi
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return result, nil
}

func xdbAddr(b []byte) netip.Addr {
	if len(b) == 4 {
		var a [4]byte
		binary.BigEndian.PutUint32(a[:], binary.LittleEndian.Uint32(b))
		return netip.AddrFrom4(a)
	}
	var a [16]byte
	copy(a[:], b)
	return netip.AddrFrom16(a)
}

// appendRangeCIDRs covers exactly the inclusive interval using the largest
// aligned prefix at each step. It works without overflowing at either maximum.
func appendRangeCIDRs(out []netip.Prefix, lo, hi netip.Addr) ([]netip.Prefix, error) {
	if !lo.IsValid() || !hi.IsValid() || lo.BitLen() != hi.BitLen() || lo.Compare(hi) > 0 {
		return nil, fmt.Errorf("invalid IP range")
	}
	for lo.IsValid() && lo.Compare(hi) <= 0 {
		bits := lo.BitLen()
		prefix := netip.PrefixFrom(lo, bits)
		last := lo
		for bits > 0 {
			candidate := netip.PrefixFrom(lo, bits-1).Masked()
			if candidate.Addr() != lo {
				break
			}
			b := lo.AsSlice()
			for bit := bits-1; bit < lo.BitLen(); bit++ {
				b[bit/8] |= 1 << (7-bit%8)
			}
			tail, _ := netip.AddrFromSlice(b)
			if tail.Compare(hi) > 0 {
				break
			}
			bits--
			prefix, last = candidate, tail
		}
		if len(out) >= maxGeneratedCIDRs {
			return nil, fmt.Errorf("generated CIDR limit exceeded")
		}
		out = append(out, prefix)
		lo = last.Next()
	}
	return out, nil
}
