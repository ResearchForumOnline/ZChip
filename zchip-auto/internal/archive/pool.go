//go:build windows && amd64

package archive

import "sync"

// Worker numbers two and three can park between blocks. Work in progress
// is never cancelled on a load change. The controller admits each new block
// under the same lock as worker selection. A buffered FIFO preserves order.
type blockPool struct {
	mu                 sync.Mutex
	ready              *sync.Cond
	ring               []*block
	head, count, limit int
	closed             bool
}

func makePool(depth, limit int) *blockPool {
	p := &blockPool{ring: make([]*block, depth), limit: limit}
	p.ready = sync.NewCond(&p.mu)
	return p
}
func (p *blockPool) set(n int) {
	p.mu.Lock()
	if n != p.limit {
		p.limit = n
		p.ready.Broadcast()
	}
	p.mu.Unlock()
}
func (p *blockPool) add(b *block) {
	p.mu.Lock()
	if p.closed || p.count >= len(p.ring) {
		p.mu.Unlock()
		panic("work queue invariant")
	}
	p.ring[(p.head+p.count)%len(p.ring)] = b
	p.count++
	// A Signal could wake only a parked worker.
	p.ready.Broadcast()
	p.mu.Unlock()
}
func (p *blockPool) next(id int) (*block, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for !p.closed && (id >= p.limit || p.count == 0) {
		p.ready.Wait()
	}
	if p.closed {
		return nil, 0
	}
	b := p.ring[p.head]
	p.ring[p.head] = nil
	p.head = (p.head + 1) % len(p.ring)
	p.count--
	return b, p.limit
}
func (p *blockPool) stop() {
	p.mu.Lock()
	p.closed = true
	p.ready.Broadcast()
	p.mu.Unlock()
}
