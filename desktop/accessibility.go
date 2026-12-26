// SPDX-License-Identifier: Apache-2.0
package desktop

import "fmt"

func SetLibraryCountAnnouncer(b *Bridge, announce func(string)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.announceLibraryCount = announce
}

func (b *Bridge) HasNativeLibraryCountAnnouncements() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.announceLibraryCount != nil
}

func (b *Bridge) AnnounceLibraryCount(loaded, total int) {
	b.mu.RLock()
	announce := b.announceLibraryCount
	b.mu.RUnlock()
	if announce != nil && loaded >= 0 && total >= loaded {
		announce(fmt.Sprintf("%d of %d matching recordings loaded.", loaded, total))
	}
}
