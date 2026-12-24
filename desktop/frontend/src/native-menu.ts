// SPDX-License-Identifier: Apache-2.0
export function bindNativeFileMenu(doc:Document,open:(()=>Promise<void>)|undefined,onError:(message:string)=>void):()=>void {
 if(!open)return()=>{};
 let active=true;
 const handler=(event:KeyboardEvent)=>{
  if(!event.altKey||event.ctrlKey||event.metaKey||event.repeat||event.key.toLowerCase()!=='f')return;
  event.preventDefault();
  void Promise.resolve().then(open).catch(()=>{if(active)onError('The native File menu could not be opened.');});
 };
 doc.addEventListener('keydown',handler,true);
 return()=>{active=false;doc.removeEventListener('keydown',handler,true);};
}

// Keep editing in the WebView so native undo, selection, and input events
// apply to the same focused control as keyboard editing.
export function editFocusedControl(doc: Document, action: string) {
  if (!['undo', 'redo', 'cut', 'copy', 'paste', 'selectAll'].includes(action)) return;
  const active = doc.activeElement;
  const target = active?.tagName === 'IFRAME' ? (active as HTMLIFrameElement).contentDocument : doc;
  const field = target?.activeElement;
  if (!field || !target) return;
  const input = field.matches('input, textarea') ? field as HTMLInputElement | HTMLTextAreaElement : undefined;
  const writable = field.matches('textarea:not([readonly]), input:not([readonly]), [contenteditable="true"]');
  const stillFocused = () => target.activeElement === field && field.isConnected;
  if (action === 'paste' && window.runtime?.ClipboardGetText) {
    if (!writable) return;
    void window.runtime.ClipboardGetText().then(text => {
      if (stillFocused()) target.execCommand?.('insertText', false, text);
    }).catch(() => {});
  } else if ((action === 'copy' || action === 'cut') && window.runtime?.ClipboardSetText) {
    if (input?.type === 'password' || action === 'cut' && !writable) return;
    const start = input?.selectionStart;
    const end = input?.selectionEnd;
    const value = input?.value;
    const selection = target.getSelection();
    const text = start != null && end != null ? value?.slice(start, end) : selection?.toString();
    if (!text) return;
    void window.runtime.ClipboardSetText(text).then(written => {
      if (!written || action !== 'cut' || !stillFocused()) return;
      const current = input ?
        input.value === value && input.selectionStart === start && input.selectionEnd === end :
        target.getSelection()?.toString() === text;
      if (current) target.execCommand?.('delete');
    }).catch(() => {});
  } else {
    target.execCommand?.(action);
  }
}
