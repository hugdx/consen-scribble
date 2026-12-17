package git

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// LargeBlob is a blob in the object store at least as large as the threshold.
type LargeBlob struct {
	Hash     string `json:"hash"`
	Path     string `json:"path"` // "" when no ref reaches it
	Size     int64  `json:"size"`
	DiskSize int64  `json:"diskSize"` // compressed size in the object store
}

// LargeFilesResult is the list of blobs, largest first.
type LargeFilesResult struct {
	Blobs     []LargeBlob `json:"blobs"`
	Truncated bool        `json:"truncated"` // more than LargeFilesCap blobs qualified
}

// BlobCommit is a commit that adds or removes a blob.
type BlobCommit struct {
	Hash      string `json:"hash"`
	ShortHash string `json:"shortHash"`
	Date      int64  `json:"date"`
	Subject   string `json:"subject"`
}

// LargeFilesCap is the most blobs LargeFiles keeps. Exported so tests can
// lower it.
var LargeFilesCap = 1000

const (
	pathProgressEvery = 50000
	maxBlobCommits    = 1000
)

// blobHeap is a min-heap by size: the root is the smallest kept blob.
type blobHeap []LargeBlob

func (h blobHeap) Len() int           { return len(h) }
func (h blobHeap) Less(i, j int) bool { return h[i].Size < h[j].Size }
func (h blobHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *blobHeap) Push(x any)        { *h = append(*h, x.(LargeBlob)) }
func (h *blobHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// LargeFiles lists the blobs of size >= minBytes in the whole object store,
// largest first, each with the first path rev-list prints for it. Two
// sequential streams; memory holds at most LargeFilesCap blobs. onLine gets
// progress text.
func (r *Runner) LargeFiles(ctx context.Context, minBytes int64, onLine func(string)) (LargeFilesResult, error) {
	res := LargeFilesResult{Blobs: []LargeBlob{}}
	if minBytes < 1 {
		return res, errors.New("minimum size must be positive")
	}
	say := func(s string) {
		if onLine != nil {
			onLine(s)
		}
	}
	say("Scanning objects…")
	if ctx.Err() != nil {
		return res, ErrCancelled
	}

	keep := LargeFilesCap
	if keep <= 0 {
		keep = 1000 // a non-positive cap would make heap[0] panic
	}
	h := &blobHeap{}
	err := r.StreamLines(ctx, nil, func(line string) error {
		f := strings.Fields(line)
		if len(f) != 4 || f[0] != "blob" {
			return nil
		}
		size, e1 := strconv.ParseInt(f[2], 10, 64)
		disk, e2 := strconv.ParseInt(f[3], 10, 64)
		if e1 != nil || e2 != nil || size < minBytes {
			return nil
		}
		b := LargeBlob{Hash: f[1], Size: size, DiskSize: disk}
		switch {
		case h.Len() < keep:
			heap.Push(h, b)
		default:
			res.Truncated = true
			if size > (*h)[0].Size {
				(*h)[0] = b
				heap.Fix(h, 0)
			}
		}
		return nil
	}, nil, "cat-file", "--batch-all-objects", "--batch-check=%(objecttype) %(objectname) %(objectsize) %(objectsize:disk)")
	if err != nil {
		return res, err
	}
	if h.Len() == 0 {
		return res, nil
	}
	blobs := []LargeBlob(*h)
	sort.Slice(blobs, func(i, j int) bool {
		if blobs[i].Size != blobs[j].Size {
			return blobs[i].Size > blobs[j].Size
		}
		return blobs[i].Hash < blobs[j].Hash
	})
	idx := make(map[string]int, len(blobs))
	for i, b := range blobs {
		idx[b.Hash] = i
	}

	if ctx.Err() != nil {
		return res, ErrCancelled
	}
	say("Finding paths…")
	pending := len(blobs)
	n := 0
	err = r.StreamLines(ctx, nil, func(line string) error {
		n++
		if n%pathProgressEvery == 0 {
			say(fmt.Sprintf("Finding paths… %d objects", n))
		}
		hash, path, ok := strings.Cut(line, " ")
		if !ok {
			return nil
		}
		if i, found := idx[hash]; found && blobs[i].Path == "" {
			blobs[i].Path = path
			if pending--; pending == 0 {
				return ErrStopStream
			}
		}
		return nil
	}, nil, "rev-list", "--objects", "--all")
	if err != nil {
		return res, err
	}
	res.Blobs = blobs
	return res, nil
}

// BlobCommits lists the commits that add or remove the blob, newest first.
// limit <= 0 means 50; more than 1000 is cut to 1000.
func (r *Runner) BlobCommits(ctx context.Context, hash string, limit int) ([]BlobCommit, error) {
	if err := checkRev(hash); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > maxBlobCommits {
		limit = maxBlobCommits
	}
	out, err := r.Run(ctx, nil, "log", "--no-show-signature", "--all", "--find-object="+hash,
		"--format=%H%x00%h%x00%ct%x00%s", "-n", strconv.Itoa(limit), "--")
	if err != nil {
		return nil, cancelled(ctx, err)
	}
	res := []BlobCommit{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, "\x00")
		if len(f) != 4 {
			continue
		}
		d, _ := strconv.ParseInt(f[2], 10, 64)
		res = append(res, BlobCommit{Hash: f[0], ShortHash: f[1], Date: d, Subject: f[3]})
	}
	return res, nil
}
