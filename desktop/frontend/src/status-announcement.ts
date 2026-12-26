// SPDX-License-Identifier: Apache-2.0
import { useEffect, useState } from 'react';
import type { NativeBridge } from './client';

export function useNativeStatusAnnouncements(bridge: NativeBridge) {
  const [supported, setSupported] = useState(false);
  useEffect(() => {
    let active = true;
    setSupported(false);
    void bridge.HasNativeStatusAnnouncements?.().then(available => {
      if (active) setSupported(available);
    }).catch(() => {});
    return () => { active = false; };
  }, [bridge]);
  return supported;
}
