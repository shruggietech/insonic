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
  const target = active instanceof HTMLIFrameElement ? active.contentDocument : doc;
  if (!target?.activeElement) return;
  if (action === 'paste' && window.runtime?.ClipboardGetText) {
    const field = target.activeElement;
    if (!field.matches('textarea:not([readonly]), input:not([readonly]), [contenteditable="true"]')) return;
    void window.runtime.ClipboardGetText().then(text => {
      if (target.activeElement === field && field.isConnected) target.execCommand?.('insertText', false, text);
    }).catch(() => {});
  } else {
    target.execCommand?.(action);
  }
}
