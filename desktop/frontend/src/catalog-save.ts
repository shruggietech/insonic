// SPDX-License-Identifier: Apache-2.0
import { useState } from 'react';
import { Client } from './client';
import type { Run } from './screens';

export function useCatalogSave(client: Client, run: Run) {
  const [saving, setSaving] = useState(false);
  const save = (action: (catalog: Client) => Promise<void>) => {
    if (saving) return;
    // A submitted mutation belongs to this workspace even when its retained
    // editor is hidden by navigation.
    const catalog = new Client(client.bridge);
    catalog.select(client.workspace);
    setSaving(true);
    run(async () => {
      try {
        await action(catalog);
      } finally {
        setSaving(false);
      }
    });
  };
  return { saving, save };
}
