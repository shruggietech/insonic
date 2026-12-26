// SPDX-License-Identifier: Apache-2.0
package desktop

import (
	"fmt"
	"strings"

	"github.com/shruggietech/insonic/internal/contracts"
)

func SetStatusAnnouncer(b *Bridge, announce func(string)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.announceStatus = announce
}

func (b *Bridge) HasNativeStatusAnnouncements() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.announceStatus != nil
}

func (b *Bridge) AnnounceLibraryCount(loaded, total int) {
	if loaded >= 0 && total >= loaded {
		b.AnnounceDesktopStatus(fmt.Sprintf("%d of %d matching recordings loaded.", loaded, total))
	}
}

func (b *Bridge) AnnounceDesktopStatus(message string) {
	if !contracts.ValidTextLength(message, 1, 512) || strings.ContainsRune(message, 0) {
		return
	}
	b.mu.RLock()
	announce := b.announceStatus
	b.mu.RUnlock()
	if announce != nil {
		announce(message)
	}
}
