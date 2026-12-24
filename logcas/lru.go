package logcas

import (
	"container/list"
	"strconv"
	"sync"
)

type cache [16]shard
type entry struct {
	hash string
	last int64
}
type shard struct {
	sync.Mutex
	order list.List
	items map[string]*list.Element
	limit int
}

func shardIndex(h string) byte { v, _ := strconv.ParseUint(h[:2], 16, 8); return byte(v) }
func (c *cache) init(size int) {
	for i := range c {
		c[i].items = make(map[string]*list.Element)
		c[i].limit = (size + 15 - i) / 16
	}
}

func (c *cache) lookup(h string) (int64, bool) {
	s := &c[shardIndex(h)%16]
	s.Lock()
	defer s.Unlock()
	if e := s.items[h]; e != nil {
		s.order.MoveToFront(e)
		return e.Value.(entry).last, true
	}
	return 0, false
}

func (c *cache) add(h string, now int64) {
	s := &c[shardIndex(h)%16]
	s.Lock()
	defer s.Unlock()
	if e := s.items[h]; e != nil {
		s.order.Remove(e)
	}
	s.items[h] = s.order.PushFront(entry{h, now})
	if s.order.Len() > s.limit {
		delete(s.items, s.order.Remove(s.order.Back()).(entry).hash)
	}
}
