// SPDX-License-Identifier: Apache-2.0
// Self-contained so the controlled renderer can evaluate the same observer.
export function desktopDensityGeometry() {
  const host = document.querySelector<HTMLElement>('[data-bb-host="wails"]');
  if (!host) throw new Error('Desktop density host is absent.');
  const target = parseFloat(getComputedStyle(host).getPropertyValue('--bb-interaction-target-minimum'));
  if (!(target >= 44)) throw new Error('The governed activation target changed.');
  const glyphs = [...host.querySelectorAll<HTMLInputElement>('input[type="checkbox"],input[type="radio"]')]
    .filter(node => node.getClientRects().length).map(node => {
      const box = node.getBoundingClientRect(), label = node.closest('label');
      const area = label?.getBoundingClientRect();
      if (!label || label.control !== node || !area || area.width + 1 < target || area.height + 1 < target
          || Math.abs(box.width - box.height) > 1 || box.width >= target || box.width <= 0)
        throw new Error('Selection glyph or compound activation target has invalid geometry.');
      return {width: box.width, height: box.height, target_width: area.width, target_height: area.height};
    });
  const actions = [...host.querySelectorAll<HTMLButtonElement>('button.bb-button')]
    .filter(node => node.getClientRects().length).map(node => {
      const box = node.getBoundingClientRect(), style = getComputedStyle(node);
      // fit-content caps long labels at the available width before wrapping.
      // A wrapped line's Range width underestimates that intrinsic maximum.
      const canvas = document.createElement('canvas').getContext('2d');
      if (!canvas) throw new Error('Text measurement is unavailable.');
      canvas.font = [style.fontStyle, style.fontWeight, style.fontSize, style.fontFamily].join(' ');
      const text = (node.textContent ?? '').replace(/\s+/g, ' ').trim();
      const spacing = parseFloat(style.letterSpacing) || 0;
      const intrinsic = canvas.measureText(text).width + Math.max(0, text.length - 1) * spacing
        + parseFloat(style.paddingLeft) + parseFloat(style.paddingRight)
        + parseFloat(style.borderLeftWidth) + parseFloat(style.borderRightWidth);
      // Recording actions have a focus-restoration span inside the table
      // cell. Inline wrappers do not own the width available to the button.
      let parent = node.parentElement;
      while (parent && ['inline', 'contents'].includes(getComputedStyle(parent).display)) parent = parent.parentElement;
      if (!parent) throw new Error('Action container is unavailable.');
      const parentStyle = getComputedStyle(parent);
      const available = parent.clientWidth - parseFloat(parentStyle.paddingLeft) - parseFloat(parentStyle.paddingRight);
      const intended = Math.max(target, Math.min(intrinsic, available));
      if (box.width + 1 < target || box.height + 1 < target || box.width > intended + 2)
        throw new Error('Action geometry: ' + text + ', width=' + box.width + ', height=' + box.height + ', intended=' + intended);
      return {width: box.width, height: box.height};
    });
  const main = host.querySelector<HTMLElement>('.desktop-content');
  if (!main || main.getBoundingClientRect().height < target) throw new Error('Header wrapping hid the main commands.');
  const shell = main.closest('.desktop-shell');
  if (shell && main.getBoundingClientRect().bottom > shell.getBoundingClientRect().bottom + 1)
    throw new Error('Desktop content escaped the scrollable workspace.');
  const header = host.querySelector<HTMLElement>('.app-header');
  const libraryName = header?.querySelector<HTMLElement>('.active-library > span');
  if (libraryName && (libraryName.clientWidth === 0
      || libraryName.scrollWidth > libraryName.clientWidth + 1
      || libraryName.scrollHeight > libraryName.clientHeight + 1)) {
    throw new Error('The active library name is clipped.');
  }
  if (header && innerWidth >= 720 && innerHeight >= 600) {
    if (header.scrollHeight > header.clientHeight + 1)
      throw new Error('The desktop toolbar needs its own scrolling at the supported viewport.');
    if (main.getBoundingClientRect().height * 3 < innerHeight * 2 - 3)
      throw new Error('Desktop controls leave too little room for the active view.');
  }
  if ([...main.querySelectorAll('[hidden]')].some(node => node.getClientRects().length))
    throw new Error('An inactive desktop pane is visible.');
  for (const node of [document.documentElement, host, main])
    if (node.scrollWidth > node.clientWidth + 1) throw new Error('Desktop horizontal overflow: ' + node.tagName + ' ' + node.clientWidth + '/' + node.scrollWidth);
  for (const node of host.querySelectorAll<HTMLElement>('.table-scroll'))
    if (node.getBoundingClientRect().right > main.getBoundingClientRect().right + 1)
      throw new Error('Table overflow escaped its own region.');
  return {glyphs, actions, main_height: main.getBoundingClientRect().height,
    toolbar_height: header?.getBoundingClientRect().height ?? 0, viewport_width: innerWidth, viewport_height: innerHeight};
}
