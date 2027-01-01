// SPDX-License-Identifier: Apache-2.0
import {uuid} from './forms';
export type Obj = Record<string, any>;
export interface Response {
  workspace_id?: string;
  runtime_session_id?: string;
  result?: any;
  error?: { code: string; message: string; diagnostics?: Obj[] };
}
export interface NativeBridge {
  OpenFileMenu?():Promise<Response>;
  NativeMenuReady?():Promise<boolean>;
  HasNativeStatusAnnouncements?(): Promise<boolean>;
  AnnounceLibraryCount?(loaded: number, total: number): Promise<void>;
  AnnounceDesktopStatus?(message: string): Promise<void>;
  OpenHelp?(): Promise<Response>;
  OpenHelpTopic?(topic: string): Promise<Response>;
  OpenHelpReference?(url:string):Promise<Response>;
  Show(): Promise<Response>;
  SetupDraft?(action: string, input: string, requestID: string): Promise<Response>;
  BackendSetup?(action:string,path:string,plan:string,protectedInput:string,mode:string,requestID:string):Promise<Response>;
  CancelOperation?(requestID:string):Promise<boolean>;
  Operate(request: Obj): Promise<Response>;
  SelectWorkspace(
    path: string,
    name: string,
    create: boolean,
  ): Promise<Response>;
  Choose(kind: string): Promise<string>;
  Playback(
    mediaID: string,
    mediaRevision: number,
    recordingRevision: number,
    documentDigest: string,
  ): Promise<Response>;
  PlaybackTrack?(mediaID:string,mediaRevision:number,recordingRevision:number,documentDigest:string,streamIndex:number):Promise<Response>;
  ClosePlayback(url: string): Promise<Response>;
  VerifyPlayback(url: string): Promise<Response>;
  Credential(args: string[], input: string): Promise<Response>;
  CompleteSmoke(response: Response): Promise<void>;
  NativeQualificationData?(): Promise<Response>;
  QualificationStep?(stage: string): Promise<boolean>;
  QualificationMenuAction?(label: string): Promise<boolean>;
  QualificationProgress?(stage: string, elapsedMilliseconds: number): Promise<boolean>;
}
declare global {
  interface Window {
    go: { desktop: { Bridge: NativeBridge } };
    runtime?: {
      EventsOn(name: string, callback: (data?: unknown) => void): (() => void) | void;
      ClipboardGetText?(): Promise<string>;
      ClipboardSetText?(text: string): Promise<boolean>;
      WindowGetSize?(): Promise<{ w: number; h: number }>;
      WindowSetSize?(width: number, height: number): void;
      WindowShow?(): void;
      WindowHide?(): void;
    };
    insonicQualification?: () => Promise<void>;
  }
}
export class RuntimeError extends Error {
  constructor(
    readonly code: string,
    message: string,
  ) {
    super(message);
  }
}
export class StaleResponse extends Error {
  constructor() {
    super('The selection changed. Refresh the current view.');
  }
}
export function result(response: Response) {
  if (response.error)
    throw new RuntimeError(response.error.code, response.error.message+(response.result?.field_errors?" "+response.result.field_errors.map((f:Obj)=>f.field+": "+f.correction).join(" "):""));
  return response.result;
}
// The catalog is authoritative; this tracks only ephemeral request ownership.
export class Client {
  workspace = '';
  generation = 0;
  answerWorkID = '';
  constructor(readonly bridge: NativeBridge) {}
  select(id: string) {
    this.answerWorkID = '';
    this.workspace = id;
    this.generation++;
  }
  invalidate() {
    this.generation++;
  }
  roster(recordingID:string) {return this.call('recordings.roster.show',recordingID)}
  updateRoster(recordingID:string,revision:number,mode:'add'|'remove'|'replace'|'clear',speakers:string[]) {
    return this.call('recordings.roster.'+mode,recordingID,{expected_revision:revision,speakers});
  }
  async call(operation: string, itemID = '', data?: Obj, signal?:AbortSignal, requestID = uuid()): Promise<any> {
    const workspace = this.workspace,
      generation = this.generation;
    const cancel=()=>{void this.bridge.CancelOperation?.(requestID).catch(()=>{})};
    if(signal?.aborted) throw new StaleResponse();
    signal?.addEventListener("abort",cancel,{once:true});
    let response:Response;
    try {response = await this.bridge.Operate({
      request_id:requestID,
      operation,
      workspace_id: workspace,
      ...(itemID ? { item_id: itemID } : {}),
      ...(data === undefined ? {} : { data }),
    });}catch(error){
      if(signal?.aborted)throw new StaleResponse();
      throw error;
    }finally{signal?.removeEventListener("abort",cancel)}
    if(signal?.aborted)throw new StaleResponse();
    if (
      generation !== this.generation ||
      workspace !== this.workspace ||
      (response.workspace_id && response.workspace_id !== workspace)
    )
      throw new StaleResponse();
    return result(response);
  }
}
export function rationalSeconds(value: string): number | null {
  if (!/^-?\d+(\/\d+)?$/.test(value)) return null;
  const [a, b = '1'] = value.split('/');
  const denominator = BigInt(b);
  if (denominator === 0n) return null;
  const milliseconds = (BigInt(a) * 1000n) / denominator;
  if (milliseconds < 0n || milliseconds > BigInt(Number.MAX_SAFE_INTEGER))
    return null;
  return Number(milliseconds) / 1000;
}
export function appendCapture(page: Obj, previous?: Obj): Obj {
  if (
    page.encoding !== 'base64' ||
    (previous &&
      (previous.sha256 !== page.sha256 || previous.next_offset !== page.offset))
  )
    throw new RuntimeError('conflict', 'The capture changed. Read it again.');
  const decoded = Uint8Array.from(atob(page.data), (c) => c.charCodeAt(0));
  const old = previous?.bytes ?? new Uint8Array();
  if (old.length + decoded.length > 64 << 20)
    throw new RuntimeError(
      'output_limit',
      'The capture exceeds the bounded desktop view. Inspect its report through the CLI.',
    );
  const bytes = new Uint8Array(old.length + decoded.length);
  bytes.set(old);
  bytes.set(decoded, old.length);
  // Decode after joining byte chunks so a multibyte character split at the
  // page boundary retains its exact representation on the following page.
  return {
    ...page,
    bytes,
    text: new TextDecoder('utf-8', { fatal: true }).decode(bytes, {
      stream: !page.complete,
    }),
  };
}
