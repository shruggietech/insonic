// SPDX-License-Identifier: Apache-2.0
import {useEffect,useLayoutEffect,useRef,useState,type ReactNode,type RefObject} from 'react';
import {Actions,Area,Button,Card,Input,Select,Table} from './components';
import {Client,StaleResponse,type Obj} from './client';
import {uuid} from './forms';
import type {Run} from './screens';
import {Assistance} from './assistance';
import {Answers} from './answers';
import {Find,type AskPassage} from './find';
import {GraphView,type Positions} from './graph-view';
import {PlaybackPlayer,usePlayback} from './playback';
import {Relationships} from './relationships';
import type {OpenSource} from './source-link';
const portable=['text-search','media-list','speaker-search','model-list','time-range','evidence-traverse','graph-view'];
function playbackIdentity(row:Obj){return {mediaID:row.media_id,mediaRevision:row.media_revision??0,recordingRevision:row.recording_revision??0,documentDigest:row.document_digest??''}}
const exploreViews = ['Find', 'Relationships', 'Ask', 'Saved Queries'] as const;
export type ExploreView = typeof exploreViews[number];

export function Explore({client, run, active, seed, selection, onRoute, openSource, openLibrary, returnFocus, openJob}: {
 client: Client; run: Run; active: boolean; seed?: { id: string };
 selection?: ExploreView; onRoute: (view: ExploreView) => void;
 openSource: OpenSource; openLibrary: () => void;
 openJob?: (id: string) => void;
 returnFocus: RefObject<HTMLElement | undefined>;
}) {
 const view = selection ?? 'Find';
 const [visited, setVisited] = useState<ExploreView[]>([]);
 const [passages, setPassages] = useState<AskPassage[]>([]);
 const [scope, setScope] = useState<'all' | 'selected'>('all');
 const lastFocus = useRef<Partial<Record<ExploreView, HTMLElement>>>({});
 const nav = useRef<HTMLElement>(null);

 useLayoutEffect(() => {
  if (!active) return;
  setVisited(previous => previous.includes(view) ? previous : [...previous, view]);
  const focus = returnFocus.current ?? lastFocus.current[view];
  returnFocus.current = undefined;
  if (focus?.isConnected && !focus.closest('[hidden]')) focus.focus();
  else if (view !== 'Find') nav.current?.querySelector<HTMLElement>('[aria-current="page"]')?.focus();
 }, [active, view, seed]);

 const togglePassage = (passage: AskPassage) => setPassages(current =>
  current.some(item => item.entityID === passage.entityID)
   ? current.filter(item => item.entityID !== passage.entityID)
   : [...current, passage]);
 const clearPassages = () => {
  setPassages([]);
  setScope('all');
 };
 const pane = (name: ExploreView, contents: ReactNode) => visited.includes(name) &&
  <section key={name} aria-label={name} hidden={view !== name}
   onFocusCapture={event => { lastFocus.current[name] = event.target; }}>
   {contents}
  </section>;

 return <>
  <nav ref={nav} className="library-browse-nav" aria-label="Explore views">
   {exploreViews.map(name => <Button key={name} variant={view === name ? 'primary' : 'secondary'}
    aria-current={view === name ? 'page' : undefined} onClick={() => onRoute(name)}>{name}</Button>)}
  </nav>
  {pane('Find', <Find client={client} run={run} active={active && view === 'Find'}
   passages={passages} onTogglePassage={togglePassage} onClear={clearPassages}
   onAsk={() => { setScope('selected'); onRoute('Ask'); }} />)}
  {pane('Relationships', <Relationships client={client} run={run} active={active && view === 'Relationships'}
   seed={seed} openSource={openSource} openLibrary={openLibrary} />)}
  {pane('Ask', <Answers client={client} run={run} active={active && view === 'Ask'} passages={passages}
   scope={scope === 'selected' && passages.length ? 'selected' : 'all'} onScope={setScope}
   onClear={clearPassages} openSource={openSource} openJob={openJob} />)}
  {pane('Saved Queries', <SavedQueries client={client} run={run} active={active && view === 'Saved Queries'} />)}
 </>;
}

function SavedQueries({client,run,active}:{client:Client;run:Run;active:boolean}){
 const [query,setQuery]=useState<Obj>({items:[]}),[operation,setOperation]=useState('text-search'),[text,setText]=useState(''),[mode,setMode]=useState('normalized'),[dialect,setDialect]=useState('ladybug-cypher'),[native,setNative]=useState('MATCH (n:Entity) RETURN n.entity_id AS id, n.kind AS kind LIMIT 100'),[params,setParams]=useState('{}');
 const [mediaID,setMediaID]=useState(''),[speakerID,setSpeakerID]=useState(''),[start,setStart]=useState(''),[end,setEnd]=useState(''),[modelKind,setModelKind]=useState(''),[depth,setDepth]=useState('1'),[relationships,setRelationships]=useState('');
 const [selected,setSelected]=useState<Obj>(),[recording,setRecording]=useState<Obj>({items:[]}),[saved,setSaved]=useState<Obj[]>([]),[versions,setVersions]=useState<Obj[]>([]),[queryID,setQueryID]=useState(''),[queryRevision,setQueryRevision]=useState(0),[title,setTitle]=useState('Current source search'),[layoutID,setLayoutID]=useState(uuid()),[layoutRevision,setLayoutRevision]=useState(0),[positions,setPositions]=useState<Positions>({}),[paused,setPaused]=useState(false);
 const [graphFilter,setGraphFilter]=useState('');
 const [indexStatus, setIndexStatus] = useState('');
 const [indexing, setIndexing] = useState(false);
 const queryRequest=useRef(0),sourceRequest=useRef(0),savedRequest=useRef(0),alive=useRef(true);
 const inventoryRead=useRef(0);
 const playback=usePlayback(client,()=>{
  sourceRequest.current++;
  setSelected(undefined);
  setRecording({items:[]});
  run(async()=>{throw new Error('The source changed or playback expired. Refresh current results before playing again.')});
 });
 const exactClock=(value:string)=>{const n=Number(value);if(!Number.isSafeInteger(n)||n<0)throw new Error('Source interval values must be exact nonnegative microsecond integers.');return n};
 // Preserve fields the compact editor does not expose, including advanced CLI queries.
 const loadedQuery=useRef<Obj|undefined>(undefined),queryEdits=useRef(new Set<string>());
 const assistanceFence=useRef(0);
 const editField=(field:string,setter:(value:string)=>void)=>(value:string)=>{assistanceFence.current++;queryRequest.current++;queryEdits.current.add(field);setter(value)};
 const queryDefinition=(cursor=''):Obj=>{
  const current:Obj=mode==='native'?{title,definition:{mode,dialect,text:native},parameters:JSON.parse(params)}:{title,definition:{mode,operation,filters:{...(text?{text}:{}),...(mediaID?{media_ids:mediaID.split(',').map(v=>v.trim()).filter(Boolean)}:{}),...(speakerID?{speaker_ids:speakerID.split(',').map(v=>v.trim()).filter(Boolean)}:{}),...(modelKind?{model_kind:modelKind}:{}),...(start&&end?{source_interval:{start_us:exactClock(start),end_us:exactClock(end)}}:{})},...(operation==='graph-view'||operation==='evidence-traverse'?{traversal:{direction:'both',max_depth:Number(depth),...(relationships?{relationship_types:relationships.split(',').map(v=>v.trim()).filter(Boolean)}:{})}}:{}),order_by:[{field:'id',direction:'asc'}],pagination:{limit:200}}};
  const base=loadedQuery.current,edits=queryEdits.current;
  const out:Obj=!base||base.definition.mode!==mode?current:JSON.parse(JSON.stringify(base));if(title)out.title=title;else delete out.title;
  if(base&&base.definition.mode===mode){
   if(edits.has('operation'))out.definition.operation=operation;
   if(mode==='normalized'){
    for(const key of ['text','media_ids','speaker_ids','model_kind','source_interval'])if(edits.has(key)){
     out.definition.filters??={};const value=current.definition.filters[key];
     if(value===undefined)delete out.definition.filters[key];else out.definition.filters[key]=value;
    }
    if(edits.has('max_depth')||edits.has('relationship_types')){
     out.definition.traversal??={direction:'both',max_depth:1};
     if(edits.has('max_depth'))out.definition.traversal.max_depth=Number(depth);
     if(edits.has('relationship_types'))out.definition.traversal.relationship_types=relationships.split(',').map(v=>v.trim()).filter(Boolean);
    }
    if(edits.has('operation')&&!['graph-view','evidence-traverse'].includes(operation))delete out.definition.traversal;
   }else{
    if(edits.has('dialect'))out.definition.dialect=dialect;
    if(edits.has('native'))out.definition.text=native;
    if(edits.has('parameters'))out.parameters=JSON.parse(params);
   }
  }
  if(cursor){out.definition.pagination??={limit:200};out.definition.pagination.cursor=cursor}
  return out;
 };
 const refreshSaved=async(signal?:AbortSignal)=>{
  const request=++inventoryRead.current;
  const response=await client.call('query.list','',undefined,signal);
  if(alive.current&&request===inventoryRead.current)setSaved(response.items);
 };
 useEffect(()=>{alive.current=true;return()=>{alive.current=false;queryRequest.current++;sourceRequest.current++}},[]);
 useEffect(()=>{
  if(!active)return;
  const controller=new AbortController();
  run(()=>refreshSaved(controller.signal));
  return()=>controller.abort();
 },[active]);
 useLayoutEffect(()=>{
  if(!active){assistanceFence.current++;queryRequest.current++;sourceRequest.current++;savedRequest.current++;inventoryRead.current++;playback.clear()}
 },[active]);
 useEffect(()=>{queryRequest.current++},[mode,operation,text,mediaID,speakerID,start,end,modelKind,depth,relationships,dialect,native,params]);
 const execute=async(cursor='',definition?:Obj)=>{
  assistanceFence.current++;
  const request=++queryRequest.current;const response=await client.call('query.run','',definition??queryDefinition(cursor));
  if(!alive.current||request!==queryRequest.current)return;setQuery(previous=>({...response,items:cursor?[...previous.items,...response.items]:response.items,edges:cursor?[...(previous.edges??[]),...(response.edges??[])]:response.edges??[]}));
 };
 const rebuild = () => run(async () => {
  setIndexing(true);
  setIndexStatus('Rebuilding the evidence graph…');
  assistanceFence.current++;
  try {
   await client.call('graph.rebuild');
   setIndexStatus('The evidence graph was rebuilt.');
   try {
    await execute();
   } catch (error) {
    if (!(error instanceof StaleResponse)) setIndexStatus('The evidence graph was rebuilt. Query results could not be refreshed; run the query again.');
   }
  } catch (error) {
   if (error instanceof StaleResponse) setIndexStatus('The rebuild outcome was not confirmed. Refresh the neighborhood to check graph freshness.');
   else setIndexStatus('Evidence indexing could not finish. Check the graph connection and try again. Library browsing remains available.');
  } finally {
   setIndexing(false);
  }
 });
 const inspect=async(row:Obj)=>{
  const request=++sourceRequest.current;playback.keepOnly(playbackIdentity(row));setSelected(row);setRecording({items:[]});
  if(row.media_id){const response=await client.call('timeline.recording',row.media_id,{pagination:{limit:100}});if(alive.current&&request===sourceRequest.current){setRecording(response);if(!row.document_digest&&response.items.length){const current=response.items[0];setSelected({...row,recording_revision:current.recording_revision,document_digest:current.document_digest})}}}
 };
 const play=(row:Obj)=>playback.play(playbackIdentity(row),row.seek_seconds??0);
 useEffect(()=>{
  if(!active||!selected?.media_id||!selected.document_digest)return;
  const controller=new AbortController();
  let checking=false;
  const check=async()=>{
   if(checking||controller.signal.aborted)return;
   checking=true;
   try {
    await client.call('recordings.cues',selected.media_id,
     {revision:selected.recording_revision,document_digest:selected.document_digest,limit:1},controller.signal);
   } catch(error) {
    if(controller.signal.aborted||error instanceof StaleResponse)return;
    sourceRequest.current++;
    playback.clear();
    setSelected(undefined);
    setRecording({items:[]});
    setQuery({items:[]});
    run(async()=>{throw new Error('The current recording changed. Refresh the results before inspecting or playing it.')});
   } finally {
    checking=false;
   }
  };
  void check();
  const timer=setInterval(check,5000);
  return()=>{controller.abort();clearInterval(timer)};
 },[active,selected?.media_id,selected?.recording_revision,selected?.document_digest]);
 const adoptQuery=(v:Obj,id="",revision=0)=>{assistanceFence.current++;queryRequest.current++;savedRequest.current++;loadedQuery.current=JSON.parse(JSON.stringify({title:v.title,definition:v.definition,...(v.parameters?{parameters:v.parameters}:{})}));queryEdits.current.clear();setQueryID(id);setQueryRevision(revision);setTitle(v.title??'');setMode(v.definition.mode);setOperation(v.definition.operation??'graph-view');setText(v.definition.filters?.text??'');setMediaID((v.definition.filters?.media_ids??[]).join(', '));setSpeakerID((v.definition.filters?.speaker_ids??[]).join(', '));setModelKind(v.definition.filters?.model_kind??'');setStart(String(v.definition.filters?.source_interval?.start_us??''));setEnd(String(v.definition.filters?.source_interval?.end_us??''));setDepth(String(v.definition.traversal?.max_depth??1));setRelationships((v.definition.traversal?.relationship_types??[]).join(','));setDialect(v.definition.dialect??'ladybug-cypher');setNative(v.definition.text??'');setParams(JSON.stringify(v.parameters??{},null,2));setLayoutRevision(0);setLayoutID(uuid());setPositions({});
 };
 const chooseSaved=async(id:string,revision=0)=>{assistanceFence.current++;
  ++queryRequest.current;const request=++savedRequest.current;const response=await client.call('query.show',id);if(!alive.current||request!==savedRequest.current)return;setVersions(response.items);const v=revision?response.items.find((value:Obj)=>value.revision===revision):response.items.at(-1);if(!v)throw new Error('The selected query version is unavailable.');adoptQuery(v,id,v.revision);
 };
 return <>
  <Card heading="Advanced query tools">
   <Assistance client={client} run={run} active={active} fence={assistanceFence} currentQuery={queryDefinition} adopt={q=>{setVersions([]);adoptQuery(q)}} executed={out=>{setVersions([]);adoptQuery(out.proposal);setQuery(out.execution)}}/>
   <Actions><Select label="Query mode" value={mode} onChange={editField('mode',setMode)} options={['normalized','native']}/>{mode==='normalized'?<Select label="Search operation" value={operation} onChange={editField('operation',setOperation)} options={portable}/>:<Select label="Native query dialect" value={dialect} onChange={editField('dialect',setDialect)} options={['ladybug-cypher','arcade-opencypher','arcade-sql']}/>}</Actions>
   {mode==='normalized'?<>
    <Input label="Words or terms" value={text} onChange={editField('text',setText)}/><Actions><Input label="Media ID filter" value={mediaID} onChange={editField('media_ids',setMediaID)}/><Input label="Speaker ID filter" value={speakerID} onChange={editField('speaker_ids',setSpeakerID)}/><Input label="Model kind filter" value={modelKind} onChange={editField('model_kind',setModelKind)}/></Actions>
    <Actions><Input label="Source interval start (microseconds)" value={start} onChange={editField('source_interval',setStart)}/><Input label="Source interval end (microseconds)" value={end} onChange={editField('source_interval',setEnd)}/><Input label="Relationship depth" type="number" value={depth} onChange={editField('max_depth',setDepth)}/><Input label="Relationship types (comma separated)" value={relationships} onChange={editField('relationship_types',setRelationships)}/></Actions>
   </>:<><Area label="Native read query" value={native} onChange={editField('native',setNative)}/><Area label="Typed parameters JSON" value={params} onChange={editField('parameters',setParams)}/></>}
   <Actions><Button onClick={()=>run(()=>execute())}>Run current query</Button><Button onClick={()=>run(async()=>{assistanceFence.current++;const request=++queryRequest.current;const r=await client.call('query.explain','',queryDefinition());if(alive.current&&request===queryRequest.current)setQuery({items:[],explanation:r})})}>Explain query</Button><Button disabled={indexing} onClick={rebuild}>Rebuild evidence graph</Button></Actions>
   {indexStatus && <p role="status">{indexStatus}</p>}
   <Input label="Saved query title" value={title} onChange={v=>{assistanceFence.current++;setTitle(v)}}/>
   <Actions><Button onClick={()=>run(async()=>{const id=queryID||uuid();const q=await client.call('query.save',id,{expected_revision:queryRevision,query:queryDefinition()});if(!alive.current)return;setQueryID(id);setQueryRevision(q.revision);await refreshSaved()})}>Save query version</Button><Button onClick={()=>{assistanceFence.current++;savedRequest.current++;setQueryID('');setQueryRevision(0);setVersions([]);setLayoutID(uuid());setLayoutRevision(0)}}>Create separate saved query</Button><Select label="Saved query" value={queryID} onChange={id=>{if(id)run(()=>chooseSaved(id))}} options={[{value:'',label:'Choose saved query'},...saved.map(q=>({value:q.query_id,label:q.title}))]}/>{versions.length>1&&<Select label="Saved query revision" value={String(queryRevision)} onChange={v=>run(()=>chooseSaved(queryID,Number(v)))} options={versions.map(v=>({value:String(v.revision),label:'Version '+v.revision}))}/> }</Actions>
   {query.graph_error&&<p role="status">Showing accepted current catalog evidence. Graph publication is unavailable ({query.graph_error}).</p>}
   {query.explanation&&<pre>{JSON.stringify(query.explanation,null,2)}</pre>}
   {operation==='graph-view'&&mode==='normalized'?<>
    <GraphView filter={graphFilter} setFilter={setGraphFilter} rows={query.items} edges={query.edges??[]} select={r=>run(()=>inspect(r))} expand={r=>run(()=>execute('',{title,definition:{mode:'normalized',operation:'graph-view',filters:{entity_ids:[r.id]},traversal:{direction:'both',max_depth:Number(depth)},pagination:{limit:200}}}))} positions={positions} setPositions={setPositions} animate={active} paused={paused} setPaused={setPaused}/>
    <Actions><Input label="Saved graph layout ID" value={layoutID} onChange={v=>{setLayoutID(v);setLayoutRevision(0)}}/><Button disabled={!queryID} onClick={()=>run(async()=>{const layout=await client.call('views.save',layoutID,{expected_revision:layoutRevision,query_id:queryID,layout:{positions,paused,filter:graphFilter,limit:200}});if(alive.current)setLayoutRevision(layout.revision)})}>Save graph layout</Button><Button onClick={()=>run(async()=>{const layout=await client.call('views.show',layoutID);if(!alive.current)return;setPositions(layout.layout.positions??{});setPaused(layout.layout.paused??false);setGraphFilter(layout.layout.filter??'');setLayoutRevision(layout.revision)})}>Load graph layout</Button></Actions>
   </>:<Table caption="Current query results" heads={['Source','Kind','Original-clock position','Action']}>{query.items.map((r:Obj,i:number)=><tr key={r.id??i}><td>{r.label??JSON.stringify(r)}</td><td>{r.kind??dialect}</td><td>{r.source_start_us??'Untimed'}</td><td>{r.media_id&&<Button onClick={()=>run(()=>inspect(r))}>Inspect source</Button>}</td></tr>)}</Table>}
   <p>{query.items.length} of {query.total??query.items.length} matching rows loaded. {Math.max(0,(query.total??query.items.length)-query.items.length)} rows not yet loaded. {Math.max(0,(query.total_edges??(query.edges??[]).length)-(query.edges??[]).length)} of {query.total_edges??(query.edges??[]).length} relationships not yet loaded.</p>{query.next_cursor&&<Button onClick={()=>run(()=>execute(query.next_cursor))}>Load more query results</Button>}
  </Card>
  {selected&&<Card heading="Current source and recording timeline">
   <p>{selected.label}</p>{selected.statement&&<><p>{selected.statement.subject} · {selected.statement.relation} · {selected.statement.object}</p><p>{selected.statement.polarity} · {selected.statement.modality} · {(selected.statement.conditions??[]).join('; ')}</p>{selected.statement.quoted_attribution&&<p>Quoted attribution: {selected.statement.quoted_attribution}</p>}</>}
   {selected.provenance&&<details><summary>Source provenance and date interpretation</summary><pre>{JSON.stringify(selected.provenance,null,2)}</pre></details>}
   <Actions>{selected.media_id&&<Button onClick={()=>run(()=>play(selected))}>Play selected source</Button>}{selected.document_digest&&<Button onClick={()=>run(async()=>{await client.call('evidence.extract',selected.media_id,{expected_revision:selected.recording_revision,document_digest:selected.document_digest,configuration:{adapter:'cue-statement',contract_version:'1',window_cues:16,overlap_cues:2}})})}>Extract literal source statements</Button>}</Actions>
   <PlaybackPlayer controller={playback} audioLabel="Recording audio" videoLabel="Recording video"/>
   <Table caption="Source-clock recording timeline" heads={['Original time (microseconds)','Current cue or assertion','Voices','Action']}>{recording.items.map((r:Obj)=><tr key={r.id}><td>{r.source_start_us??'Untimed'} {r.source_end_us?'to '+r.source_end_us:''}</td><td>{r.text||r.label}</td><td>{[...(r.local_speaker_ids??[]),...(r.speaker_ids??[])].join(', ')}</td><td><Button onClick={()=>run(()=>play(r))}>Play from source</Button><Button onClick={()=>{sourceRequest.current++;playback.keepOnly(playbackIdentity(r));setSelected(r)}}>Inspect evidence</Button></td></tr>)}</Table>
   {recording.next_cursor&&<Button onClick={()=>run(async()=>{const request=sourceRequest.current;const response=await client.call('timeline.recording',selected.media_id,{pagination:{limit:100,cursor:recording.next_cursor}});if(alive.current&&request===sourceRequest.current)setRecording(previous=>({...response,items:[...previous.items,...response.items]}))})}>Load more recording intervals</Button>}
  </Card>}
 </>;
}
