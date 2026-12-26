// SPDX-License-Identifier: Apache-2.0
import test from 'node:test';
import assert from 'node:assert/strict';
import {JSDOM} from 'jsdom';
import {emptyLibrary,validateNativeRequest} from './contracts.mjs';
const dom=new JSDOM('<!doctype html><html><body><div id="root"></div></body></html>',{url:'http://wails.localhost'});
for(const key of ['window','document','HTMLElement','HTMLInputElement','HTMLTextAreaElement','HTMLSelectElement','Event','MouseEvent'])globalThis[key]=dom.window[key];
globalThis.IS_REACT_ACT_ENVIRONMENT=true;window.matchMedia=()=>({matches:false,addEventListener(){},removeEventListener(){}});
const {act,createElement}=await import('react'),{createRoot}=await import('react-dom/client'),{App}=await import('../.test-build/App.js'),{forceStep}=await import('../.test-build/graph-view.js');
const wid='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',mid='bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb',qid='cccccccc-cccc-4ccc-8ccc-cccccccccccc';
let root;
const tick=async()=>{for(let i=0;i<4;i++)await act(()=>new Promise(r=>setTimeout(r,0)))};
function button(text){const b=[...document.querySelectorAll('button')].find(b=>b.textContent===text&&!b.closest('[hidden]'));assert.ok(b,'Missing '+text);return b}
async function click(text){
 if(text==='Speakers'&&!document.querySelector('[aria-label="People & Terms subsections"]')){
  await act(async()=>button('People & Terms').click());await tick();
 }
 await act(async()=>button(text).click());await tick();
}
async function fill(label,value){const l=[...document.querySelectorAll('label')].find(l=>l.textContent===label);assert.ok(l,'Missing '+label);const f=document.getElementById(l.htmlFor);await act(async()=>{const proto=f.tagName==='SELECT'?HTMLSelectElement.prototype:f.tagName==='TEXTAREA'?HTMLTextAreaElement.prototype:HTMLInputElement.prototype;Object.getOwnPropertyDescriptor(proto,'value').set.call(f,value);f.dispatchEvent(new Event('input',{bubbles:true}));f.dispatchEvent(new Event('change',{bubbles:true}))});await tick()}
const row={id:'cue:'+mid,kind:'cue',label:'Source statement',text:'Source statement',media_id:mid,media_revision:4,recording_revision:9,document_digest:'5'.repeat(64),source_start_us:'2000000',source_end_us:'3000000',seek_seconds:2,local_speaker_ids:[mid],speaker_ids:[]};
function mock(){
 const calls=[],queries=[];
 const bridge={
  calls,Show:async()=>({workspace_id:wid,result:{display_name:'Explore fixture'}}),
  Operate:async(request)=>{const check=validateNativeRequest(request);assert.equal(check.valid,true,request.operation+': '+check.errors);calls.push(request);let value={items:[]};
   switch(request.operation){
    case 'timeline.library':value=emptyLibrary();break;
    case 'settings.show':value={sections:{appearance:{value:{theme:'system',reduced_motion:true}}}};break;
    case 'timeline.recording':value={items:[row],total:1};break;
    case 'query.run':value={items:[row,{id:'speaker:'+qid,kind:'speaker',label:'Mapped person'}],edges:[{id:'edge',from:row.id,to:'speaker:'+qid,kind:'maps-to'}],total:2};break;
    case 'query.list':value={items:[...new Map(queries.map(q=>[q.query_id,q])).values()]};break;
    case 'query.show':value={items:queries.filter(q=>q.query_id===request.item_id)};break;
    case 'query.save':value={...request.data.query,query_id:request.item_id,revision:request.data.expected_revision+1,parameters:{},validations:[]};queries.push(value);break;
    case 'views.save':value={id:request.item_id,query_id:request.data.query_id,revision:3,layout:request.data.layout};bridge.layout=value;break;
    case 'views.show':value=bridge.layout;break;
    case 'graph.rebuild':value={fresh:true};break;
    case 'evidence.extract':value={work_id:qid};break;
   }return {workspace_id:wid,result:value};
  },
  SelectWorkspace:async()=>({}),Choose:async()=>'',Playback:async(...args)=>{calls.push({operation:'Playback',args});return {result:{url:'/media/source',mime_type:'audio/wav',timeline_offset_seconds:0}}},
  ClosePlayback:async(url)=>{calls.push({operation:'ClosePlayback',url});return {result:{}}},
  VerifyPlayback:async()=>({result:{valid:true}}),Credential:async()=>({}),CompleteSmoke:async()=>{}
 };return bridge;
}
async function mount(b){window.localStorage.clear();document.body.innerHTML='<div id="root"></div>';root=createRoot(document.getElementById('root'));await act(async()=>root.render(createElement(App,{bridge:b})));await tick();await click('Explore')}
async function unmount(){await act(async()=>root.unmount())}
test('Find searches by phrase and known speaker and plays the accepted source time', async()=>{
 const b=mock(), operate=b.Operate;
 b.Operate=async request=>{
  const response=await operate(request);
  if(request.operation==='speakers.list')response.result={items:[{speaker:{id:qid,name:'Alex'}}]};
  if(request.operation==='query.run')response.result={items:[{...row,media_title:'Meeting notes',speaker_ids:[qid],speaker_names:['Alex']}],total:1};
  return response;
 };
 await mount(b);await click('Find');await fill('Search phrase','Source statement');await fill('Known speaker',qid);
 await click('Search passages');
 const request=b.calls.find(call=>call.operation==='query.run');
 assert.deepEqual(request.data.definition.filters,{text:'Source statement',speaker_ids:[qid]});
 const table=document.querySelector('table');
 assert.match(table.textContent,/Meeting notes.*Alex.*Source statement.*0:02/);
 assert.equal(b.calls.some(call=>call.operation==='Playback'),false);
 await click('Play passage');
 assert.deepEqual(b.calls.find(call=>call.operation==='Playback').args,[mid,4,9,'5'.repeat(64)]);
 await unmount();
});

test('Find passes selected current cues across searches to Ask and can clear the scope', async () => {
  const b = mock();
  const operate = b.Operate;
  const first = {...row, cue_id: 'first-cue', media_title: 'Meeting notes'};
  const second = {...row, cue_id: 'second-cue', media_id: qid, media_title: 'Follow-up'};
  b.Operate = async request => {
    const response = await operate(request);
    if (request.operation === 'query.run') {
      const selected = request.data.definition.filters.text === 'Follow-up excerpt' ? second : first;
      response.result = {items: [{...selected, id: `cue:${selected.cue_id}`}], total: 1};
    }
    if (request.operation === 'query.assistance-show') {
      response.result = {configuration: {enabled: true, adapter: 'ollama', contract_version: '1',
        route: 'local', endpoint: 'http://127.0.0.1:11434', model: 'local-model'}};
    }
    if (request.operation === 'answers.request') {
      response.result = {work_id: request.request_id, state: 'failed'};
    }
    if (request.operation === 'work.show') {
      response.result = {work_id: request.item_id, state: 'failed'};
    }
    return response;
  };
  await mount(b);
  try {
    await click('Find');
    await fill('Search phrase', 'Source statement');
    await click('Search passages');
    await click('Select for Ask');
    await fill('Search phrase', 'Follow-up excerpt');
    await click('Search passages');
    await click('Select for Ask');
    assert.match(document.body.textContent, /2 passages selected/);
    await click('Ask from selected passages');
    await fill('Question', 'What do both recordings say?');
    await click('Jobs');
    await click('Return to Explore');
    assert.equal(document.querySelector('[aria-label="Ask"] textarea').value,'What do both recordings say?');
    await click('Find');
    assert.equal(document.querySelector('[aria-label="Find"] input').value,'Follow-up excerpt');
    await click('Ask');
    assert.match(document.body.textContent, /Using 2 selected passages/);
    await fill('Question', 'What do both recordings say?');
    await click('Ask question');
    const scoped = b.calls.filter(call => call.operation === 'answers.request').at(-1).data.request;
    assert.deepEqual(scoped.filters, {
      entity_ids: [`cue:${mid}:${first.document_digest}:${first.cue_id}`,
        `cue:${qid}:${second.document_digest}:${second.cue_id}`],
      media_ids: [mid, qid],
    });
    assert.deepEqual(scoped.budget, {neighbor_cues: 0});
    assert.deepEqual(scoped.traversal, {direction: 'both', max_depth: 1, relationship_types: ['contains-cue']});
    await click('Clear selection');
    await click('Ask question');
    const unscoped = b.calls.filter(call => call.operation === 'answers.request').at(-1).data.request;
    assert.deepEqual(unscoped, {version: '1.8.0', question: 'What do both recordings say?'});
    b.SelectWorkspace=async()=>({workspace_id:wid,result:{workspace_id:wid,display_name:'Restored library'}});
    await click('Change library');
    await fill('Workspace path','C:/fixture/restored');
    await click('Open workspace');
    await click('Explore');
    await click('Find');
    assert.equal(document.querySelector('[aria-label="Find"] input').value,'');
    await click('Ask');
    assert.equal(document.querySelector('[aria-label="Ask"] textarea').value,'');
    assert.doesNotMatch(document.body.textContent,/Previous answer job|Answer job failed/);
  } finally {
    await unmount();
  }
});

test('Ask reloads the elected provider and recovers an accepted job after navigating away during admission', async () => {
 const b=mock(), operate=b.Operate;
 let model='initial-model', admitted, finish;
 b.Operate=async request=>{
  const response=await operate(request);
  if(request.operation==='query.assistance-show')response.result={configuration:{
   enabled:true,route:'local',model,adapter:'ollama',contract_version:'1',endpoint:'http://127.0.0.1:11434',
  }};
  if(request.operation==='answers.request'){
   admitted={work_id:request.request_id,state:'failed',error:'provider_unavailable'};
   return new Promise(resolve=>{finish=()=>resolve({...response,result:admitted})});
  }
  if(request.operation==='work.show')response.result=admitted;
  return response;
 };
 await mount(b);
 try {
  await click('Ask');
  await fill('Question','Keep this question');
  await click('Saved Queries');
  model='current-model';
  await click('Ask');
  const provider=[...document.querySelectorAll('label')].find(label=>label.textContent==='Answer provider');
  assert.match(document.getElementById(provider.htmlFor).textContent,/current-model/);
  await click('Ask question');
  assert.equal(b.calls.find(call=>call.operation==='answers.request').data.configuration.provider.model,model);
  await click('Jobs');
  await act(async()=>finish());
  await click('Return to Explore');
  assert.equal(document.querySelector('[aria-label="Ask"] textarea').value,'Keep this question');
  assert.match(document.querySelector('[aria-label="Ask"]').textContent,/Answer job failed.*provider unavailable/s);
  assert.equal(b.calls.filter(call=>call.operation==='answers.request').length,1);
  assert.ok(b.calls.some(call=>call.operation==='work.show'&&call.item_id===admitted.work_id));
 } finally {await unmount();}
});

test('switching from Ask to Find suppresses the abandoned provider read without hiding runtime failures', async () => {
 const b=mock(), operate=b.Operate;
 let finish;
 b.Operate=async request=>{
  if(request.operation==='query.assistance-show')return new Promise(resolve=>{finish=resolve});
  if(request.operation==='query.run')return {error:{code:'unavailable',message:'The current search is unavailable.'}};
  return operate(request);
 };
 await mount(b);
 try {
  await click('Ask');
  await click('Find');
  await act(async()=>finish({workspace_id:wid,error:{code:'cancelled',message:'Operation cancelled.'}}));
  await tick();
  assert.equal(document.querySelector('[role=alert]'),null);
  await fill('Search phrase','a new search');
  await click('Search passages');
  assert.match(document.querySelector('[role=alert]').textContent,/current search is unavailable/);
 } finally {await unmount();}
});
test('Relationships expands and inspects a late citation, then restores list state and focus', async () => {
 const b=mock(), operate=b.Operate;
 const speaker='speaker:'+qid, cue='cue:'+mid+':'+row.document_digest+':later';
 const citation={media_id:mid,media_revision:4,recording_revision:9,document_digest:row.document_digest,
  source_digest:'4'.repeat(64),cue_id:'later',quote:'Later passage',start_us:'18950000',end_us:'20000000'};
 const seed={id:speaker,kind:'speaker',label:'Alex'};
 const evidence={id:cue,kind:'cue',label:'Later passage'};
 let state='current', changed=false, firstLoad, mediaReads=0;
 b.Operate=async request=>{
  const response=await operate(request);
  if(request.operation==='speakers.list')return {...response,result:{items:[{speaker:{id:qid,name:'Alex'}}]}};
  if(request.operation==='graph.neighborhood'){
   const atRoot=request.data.node===speaker;
   return {...response,result:{root:atRoot?seed:evidence,nodes:[atRoot?evidence:seed],adapter:'ladybugdb',
    graph_state:state,basis:'basis',edges:state==='current'?[{id:'edge-one',kind:'mentions-term',from:cue,to:speaker,citation}]:[]}};
  }
  if(request.operation==='media.show'){
   const current={...response,result:{id:mid,title:'Late source',class:'audio',revision:4,digest:citation.source_digest}};
   if(++mediaReads===1)return new Promise(resolve=>{firstLoad=()=>resolve(current)});
   return current;
  }
  if(request.operation==='recordings.cues')return {...response,result:{revision:changed?10:9,document_digest:row.document_digest,cues:[]}};
  return response;
 };
 await mount(b);
 try {
  assert.equal(document.querySelector('[aria-label="Explore views"] [aria-current]').textContent,'Find');
  await click('Relationships');
  await fill('Start with','speaker');
  await fill('Speaker',qid);
  await click('Show connections');
  const relationships = document.querySelector('[aria-label="Relationships"]');
  const status = relationships.querySelector('[role="status"]');
  assert.equal(status.getAttribute('aria-live'), 'polite');
  await fill('Filter connections','no such passage');
  assert.equal(status.textContent,'No connections match this view.');
  await click('List view');
  assert.equal(relationships.querySelector('[role="status"]'),status);
  assert.equal(status.textContent,'No connections match this view.');
  await fill('Filter connections','Later passage');
  assert.equal(status.textContent,'1 connection shown.');
  assert.equal(button('Inspect connection').getAttribute('aria-label'),
   'Inspect connection: Mentions term, Later passage to Alex');
  await click('Expand Later passage');
  assert.equal(b.calls.filter(x=>x.operation==='graph.neighborhood').at(-1).data.basis,'basis');
  await click('Inspect connection');
  assert.match(document.body.textContent,/0:18.95 to 0:20/);
  await click('Play cited source');
  await click('Jobs');
  await act(async()=>firstLoad());
  await click('Library');
  assert.equal(mediaReads,2);
  const player=document.querySelector('audio[aria-label="Original audio"]');
  await act(async()=>player.dispatchEvent(new Event('loadedmetadata')));
  assert.equal(player.currentTime,18.95);
  let paused = true;
  Object.defineProperty(player,'paused',{get:()=>paused});
  player.play=async()=>{paused=false;player.dispatchEvent(new Event('playing'));};
  player.pause=()=>{paused=true;player.dispatchEvent(new Event('pause'));};
  await click('Start playback');
  assert.equal(player.paused,false);
  await click('Pause playback');
  assert.equal(player.paused,true);
  await click('Jobs');
  await click('Library');
  assert.equal(mediaReads,2);
  assert.equal(b.calls.filter(x=>x.operation==='Playback').length,1);
  await click('Back to Explore');
  assert.equal(document.activeElement,button('Play cited source'));
  changed=true;
  await click('Play cited source');
  assert.match(document.body.textContent,/earlier version of the recording/);
  assert.equal(b.calls.filter(x=>x.operation==='Playback').length,1);
  await click('Back to Explore');
  state='unavailable';
  await click('Refresh neighborhood');
  assert.match(document.body.textContent,/graph is unavailable/);
  await click('Browse Library');
  assert.equal(document.querySelector('h1').textContent,'Library');
  assert.equal(document.activeElement, document.querySelector('h1'));
 } finally {await unmount();}
});

test('Relationships announces completed results, repeated failures, and recovery once', async () => {
 const b = mock(), operate = b.Operate;
 const speaker = {id: 'speaker:' + qid, kind: 'speaker', label: 'Alex'};
 const cue = {id: 'cue:' + mid, kind: 'cue', label: 'Source statement'};
 const announced = [];
 let state = 'empty', finish;
 b.HasNativeStatusAnnouncements = async () => true;
 b.AnnounceDesktopStatus = async message => { announced.push(message); };
 b.Operate = async request => {
  const response = await operate(request);
  if (request.operation === 'speakers.list') {
   return {...response, result: {items: [{speaker: {id: qid, name: 'Alex'}}]}};
  }
  if (request.operation !== 'graph.neighborhood') return response;
  if (state === 'conflict') return {...response, error: {code: 'conflict', message: 'Changed'}};
  const result = {
   root: speaker, nodes: [cue], adapter: 'ladybugdb', basis: 'basis',
   graph_state: state === 'unavailable' ? state : 'current',
   edges: state === 'recovered' ? [{id: 'edge', kind: 'mentions-term', from: cue.id, to: speaker.id}] : [],
  };
  if (state === 'pending') return new Promise(resolve => { finish = () => resolve({...response, result}); });
  return {...response, result};
 };
 await mount(b);
 try {
  await click('Relationships');
  await fill('Start with', 'speaker');
  await fill('Speaker', qid);
  await click('Show connections');
  const status = document.querySelector('[aria-label="Relationships"] [role="status"]');
  const empty = 'No connections match this view.';
  const unavailable = 'The evidence graph is unavailable. Browse recordings in the Library or refresh this neighborhood.';
  const conflict = 'The graph changed. Refresh the neighborhood to see its current connections.';
  assert.equal(status.getAttribute('aria-live'), 'off');
  assert.equal(status.textContent, empty);
  await click('List view');
  assert.deepEqual(announced, [empty]);
  const refresh = button('Refresh neighborhood');
  refresh.focus();
  state = 'unavailable';
  await click('Refresh neighborhood');
  await click('Refresh neighborhood');
  assert.equal(document.activeElement, refresh);
  assert.equal(status.textContent, unavailable);
  assert.deepEqual(announced, [empty, unavailable, unavailable]);
  state = 'conflict';
  await click('Refresh neighborhood');
  assert.equal(status.textContent, conflict);
  state = 'recovered';
  await click('Refresh neighborhood');
  assert.equal(status.textContent, '1 connection shown.');
  state = 'pending';
  await click('Refresh neighborhood');
  assert.equal(status.textContent, 'Loading connections…');
  assert.equal(refresh.getAttribute('aria-disabled'), 'true');
  const reads = b.calls.filter(call => call.operation === 'graph.neighborhood').length;
  await click('Refresh neighborhood');
  assert.equal(b.calls.filter(call => call.operation === 'graph.neighborhood').length, reads);
  await click('Jobs');
  await act(async () => finish());
  await click('Explore');
  assert.deepEqual(announced, [empty, unavailable, unavailable, conflict, '1 connection shown.']);
 } finally {await unmount();}
});

test('Back recovers the previous recording after a different citation partially loads', async () => {
 const b=mock(),operate=b.Operate,first='dddddddd-dddd-4ddd-8ddd-dddddddddddd';
 const speaker='speaker:'+qid,cue='cue:'+mid+':'+row.document_digest+':later';
 const citation={media_id:mid,media_revision:4,recording_revision:9,document_digest:row.document_digest,
  source_digest:'4'.repeat(64),cue_id:'later',quote:'Later passage',start_us:'18950000',end_us:'20000000'};
 let holdNext=false,finishSecond;
 b.Operate=async request=>{
  const response=await operate(request);
  const current=value=>({...response,result:value});
  if(request.operation==='timeline.library'&&request.data?.view==='recordings')
   return current({...emptyLibrary(),total:1,items:[{id:first,title:'First recording',media_type:'audio',transcript:'ready'}]});
  if(request.operation==='speakers.list')return current({items:[{speaker:{id:qid,name:'Alex'}}]});
  if(request.operation==='graph.neighborhood')return current({
   root:{id:speaker,kind:'speaker',label:'Alex'},nodes:[{id:cue,kind:'cue',label:'Later passage'}],
   adapter:'ladybugdb',graph_state:'current',basis:'basis',
   edges:[{id:'edge-one',kind:'mentions-term',from:cue,to:speaker,citation}],
  });
  if(request.operation==='media.show'){
   if(request.item_id===mid)holdNext=true;
   return current({id:request.item_id,title:request.item_id===first?'First recording':'Cited recording',
    class:'audio',revision:4,digest:citation.source_digest});
  }
  if(request.operation==='pipelines.list'&&holdNext){
   holdNext=false;
   return new Promise(resolve=>{finishSecond=()=>resolve(response)});
  }
  if(request.operation==='recordings.cues')return current({revision:9,document_digest:row.document_digest,cues:[]});
  return response;
 };
 await mount(b);
 try {
  await click('Relationships');
  await fill('Start with','speaker');await fill('Speaker',qid);
  await click('Show connections');await click('List view');await click('Inspect connection');
  await click('Library');await click('Recordings');await click('Open First recording');
  await click('Explore');
  await click('Play cited source');
  const title=()=>document.querySelector('[aria-label="Recording details"] h2')?.textContent;
  assert.equal(title(),'Cited recording');
  assert.equal(typeof finishSecond,'function');
  await click('Back');await click('Back');
  await act(async()=>finishSecond());
  await tick();
  assert.equal(document.querySelector('h1').textContent,'Library');
  assert.equal(title(),'First recording');
 } finally {await unmount()}
});

test('a contextual Relationships seed resumes after navigating away during its first read', async () => {
 const b=mock(), operate=b.Operate;
 const seed='speaker:'+qid;
 let first, reads=0;
 b.Operate=async request=>{
  const response=await operate(request);
  if(request.operation==='speakers.list')return {...response,result:{items:[{speaker:{id:qid,name:'Alex'}}]}};
  if(request.operation==='graph.neighborhood'){
   const current={...response,result:{root:{id:seed,kind:'speaker',label:'Alex'},nodes:[],edges:[],adapter:'ladybugdb',
    graph_state:'current',basis:'basis'}};
   if(++reads===1)return new Promise(resolve=>{first=()=>resolve(current)});
   return current;
  }
  return response;
 };
 await mount(b);
 try {
  await click('Speakers');
  await click('Explore relationships');
  assert.equal(reads,1);
  await click('Jobs');
  await act(async()=>first());
  await click('Return to Explore');
  assert.equal(reads,2);
  const relationships = document.querySelector('[aria-label="Relationships"]');
  assert.equal(relationships.querySelector('h3').textContent, 'Alex');
  assert.equal(relationships.querySelector('[role="status"]').textContent, 'No connections match this view.');
  assert.ok(b.calls.filter(call=>call.operation==='graph.neighborhood').every(call=>call.data.node===seed));
 } finally {await unmount();}
});

test('Terms refreshes its pipeline choices after leaving during the first read', async () => {
  const b = mock(), operate = b.Operate;
  let finish, reads = 0;
  b.Operate = async request => {
    const response = await operate(request);
    if (request.operation !== 'pipelines.list') return response;
    if (++reads === 1) return new Promise(resolve => { finish = () => resolve(response); });
    return { ...response, result: { items: [{ id: qid, name: 'Saved recognition pipeline' }] } };
  };
  await mount(b);
  try {
    await click('People & Terms');
    await click('Terms');
    await fill('Canonical term', 'Unsubmitted vocabulary');
    assert.equal(typeof finish, 'function');
    await click('Library');
    await act(async () => finish());
    await click('Back');
    assert.equal(reads, 2);
    const field = label => [...document.querySelectorAll('label')].find(node => node.textContent === label)?.control;
    assert.match(field('Preview pipeline').textContent, /Saved recognition pipeline/);
    assert.equal(field('Canonical term').value, 'Unsubmitted vocabulary');
  } finally {
    await unmount();
  }
});

for (const { catalog, view, noun, field, submit, initialRevision } of [
  { catalog: 'terms', view: 'Terms', noun: 'term', field: 'Canonical term', submit: 'Save term', initialRevision: 0 },
  { catalog: 'speakers', view: 'Speakers', noun: 'speaker', field: 'Speaker name', submit: 'Save speaker and aliases', initialRevision: 3 },
]) {
  test(`${view} reconciles a save after leaving and returning while it is pending`, async () => {
    const b = mock(), operate = b.Operate;
    let item = initialRevision ? { speaker: { id: qid, name: 'Original', state: 'active', revision: initialRevision }, aliases: [] } : undefined;
    let finish, acceptedID;
    const revisions = [];
    b.Operate = async request => {
      const response = await operate(request);
      if (request.operation === catalog + '.list')
        return { ...response, result: { items: item ? [item] : [] } };
      if (request.operation === catalog + '.show')
        return { ...response, result: item };
      if (request.operation === catalog + '.set') {
        revisions.push(request.data.expected_revision);
        const revision = request.data.expected_revision + 1;
        item = catalog === 'terms'
          ? { ...request.data.term, revision }
          : { speaker: { ...request.data.speaker, revision }, aliases: request.data.aliases };
        if (revisions.length === 1) {
          acceptedID = request.item_id;
          return new Promise(resolve => { finish = () => resolve({ ...response, result: item }); });
        }
        assert.equal(request.item_id, acceptedID);
        return { ...response, result: item };
      }
      return response;
    };
    await mount(b);
    try {
      await click('People & Terms');
      if (view === 'Terms') await click('Terms');
      if (initialRevision) await click('Edit Original');
      await fill(field, 'Accepted update');
      await click(submit);
      assert.equal(typeof finish, 'function');
      await click('Library');
      await click('Back');
      assert.equal(button(submit).disabled, true);
      await fill(field, 'Next draft');
      await act(async () => finish());
      await tick();
      assert.ok(button('Edit Accepted update'));
      const editor = view === 'Speakers' ? 'Identity and aliases' : 'Edit ' + noun;
      assert.ok([...document.querySelectorAll('h2')].some(heading => heading.textContent === editor));
      await click(submit);
      assert.deepEqual(revisions, [initialRevision, initialRevision + 1]);
      assert.ok(button('Edit Next draft'));
    } finally {
      await unmount();
    }
  });
}

test('a biography policy save reconciles its accepted revision after leaving Speakers', async () => {
  const b = mock(), operate = b.Operate;
  let policy = {
    revision: 2, selected_mode: 'off',
    policy: {mode: 'off', stale_days: 180, max_run_calls: 12, max_run_ms: 600000},
  };
  let finish;
  const revisions = [];
  b.Operate = async request => {
    const response = await operate(request);
    if (request.operation !== 'speakers.biography-policy') return response;
    if (request.data) {
      const { expected_revision, mode } = request.data;
      assert.equal(expected_revision, policy.revision);
      revisions.push(expected_revision);
      policy = {revision: expected_revision + 1, selected_mode: mode, policy: {...policy.policy, mode}};
      if (revisions.length === 1)
        return new Promise(resolve => { finish = () => resolve({...response, result: policy}); });
    }
    return {...response, result: policy};
  };
  await mount(b);
  try {
    await click('People & Terms');
    await click('Read biography policy');
    await fill('Default biography mode', 'saved-only');
    await click('Save biography policy');
    assert.equal(typeof finish, 'function');
    await click('Library');
    await click('Back');
    assert.equal(button('Save biography policy').disabled, true);
    await act(async () => finish());
    await tick();
    assert.equal(button('Save biography policy').disabled, false);
    await fill('Default biography mode', 'off');
    await click('Save biography policy');
    assert.deepEqual(revisions, [2, 3]);
    assert.equal(policy.selected_mode, 'off');
  } finally {
    await unmount();
  }
});

test('Explore graph and accessible table share nodes, save immutable definitions and separate layout with CAS',async()=>{
 const b=mock();await mount(b);await click('Saved Queries');await fill('Search operation','graph-view');await click('Run current query');assert.ok(document.querySelector('svg[aria-label^="Evidence graph"]'));assert.match(document.body.textContent,/Accessible graph nodes/);await click('Save query version');const first=b.calls.find(r=>r.operation==='query.save');assert.equal(first.data.expected_revision,0);assert.equal(first.data.query.definition.operation,'graph-view');
 await click('Save query version');assert.equal(b.calls.filter(r=>r.operation==='query.save').at(-1).data.expected_revision,1);await click('Save graph layout');const layout=b.calls.find(r=>r.operation==='views.save');assert.equal(layout.data.query_id,first.item_id);assert.equal(layout.data.expected_revision,0);assert.ok(Object.keys(layout.data.layout.positions).length>0);assert.ok(!JSON.stringify(layout.data).includes('Source statement'));await click('Expand relationships');assert.deepEqual(b.calls.filter(r=>r.operation==='query.run').at(-1).data.definition.filters.entity_ids,[row.id]);await unmount();
});
test('editing a query discards delayed results and native incompatibility leaves saved definitions available',async()=>{
 const b=mock(),operate=b.Operate;let finish; b.Operate=async r=>{if(r.operation==='query.run')return new Promise(resolve=>{finish=resolve});return operate(r)};
 await mount(b);await click('Saved Queries');await click('Run current query');await fill('Words or terms','changed');await act(async()=>finish({workspace_id:wid,result:{items:[{id:'late',label:'Obsolete response'}],total:1}}));await tick();assert.doesNotMatch(document.body.textContent,/Obsolete response/);
 b.Operate=async r=>{if(r.operation==='query.run')return {error:{code:'unsupported_capability',message:'The selected backend does not support this dialect.'}};return operate(r)};
 await fill('Query mode','native');await fill('Native query dialect','arcade-sql');await fill('Native read query','SELECT entity_id FROM Entity LIMIT :limit');await fill('Typed parameters JSON','{"limit":{"type":"integer","value":10}}');await click('Save query version');await click('Run current query');assert.match(document.querySelector('[role=alert]').textContent,/does not support this dialect/);assert.ok(button('Save query version'));await unmount();
});

test('Saved Queries reloads an abandoned inventory without losing the active editor',async()=>{
 const b=mock(),operate=b.Operate;
 let finish,reads=0;
 b.Operate=async request=>{
  if(request.operation!=='query.list')return operate(request);
  if(++reads===1)return new Promise(resolve=>{finish=resolve});
  return {workspace_id:wid,result:{items:[{query_id:qid,title:'Existing saved query'}]}};
 };
 await mount(b);
 try {
  await click('Saved Queries');
  await fill('Words or terms','draft text');
  await click('Jobs');
  await act(async()=>finish({workspace_id:wid,result:{items:[]}}));
  await click('Return to Explore');
  assert.equal(reads,2);
  const query=[...document.querySelectorAll('label')].find(label=>label.textContent==='Saved query');
  const editor=[...document.querySelectorAll('label')].find(label=>label.textContent==='Words or terms');
  assert.match(document.getElementById(query.htmlFor).textContent,/Existing saved query/);
  assert.equal(document.getElementById(editor.htmlFor).value,'draft text');
 } finally {await unmount();}
});

test('returning to Saved Queries revalidates retained recording evidence',async()=>{
 const b=mock(),operate=b.Operate;
 let obsolete=false,checks=0;
 b.Operate=async request=>{
  const response=await operate(request);
  if(request.operation==='recordings.cues'){
   checks++;
   if(obsolete)return {workspace_id:wid,error:{code:'conflict',message:'Changed recording'}};
  }
  return response;
 };
 await mount(b);
 try {
  await click('Saved Queries');
  await click('Run current query');
  await click('Inspect source');
  assert.match(document.body.textContent,/Current source and recording timeline/);
  const before=checks;
  await click('Find');
  obsolete=true;
  await click('Saved Queries');
  assert.ok(checks>before);
  assert.doesNotMatch(document.body.textContent,/Current source and recording timeline/);
  assert.match(document.querySelector('[role=alert]').textContent,/recording changed/);
 } finally {await unmount();}
});
test('force layout remains finite and deterministic for isolated, linked and coincident nodes',()=>{
 const ids=['a','b','c'],edges=[{from:'a',to:'b'}],initial={a:{x:400,y:240},b:{x:400,y:240}};
 assert.deepEqual(forceStep(ids,edges,initial,0),forceStep(ids,edges,initial,0));let p=initial;for(let i=0;i<180;i++)p=forceStep(ids,edges,p,i);for(const value of Object.values(p)){assert.ok(Number.isFinite(value.x)&&Number.isFinite(value.y));assert.ok(value.x>=30&&value.x<=770)}
});

test('late source ticket is closed after selection changes',async()=>{
 const b=mock(),operate=b.Operate;let resolve;b.Playback=async()=>new Promise(r=>{resolve=r});
 b.Operate=async request=>{const response=await operate(request);if(request.operation==='query.run')response.result.items[1].media_id=qid;return response};
 await mount(b);
 await click('Saved Queries');await click('Run current query');await click('Inspect source');
 await act(async()=>button('Play from source').click());await tick();
 const second=[...document.querySelectorAll('button')].filter(x=>x.textContent==='Inspect source')[1];await act(async()=>second.click());await tick();
 await act(async()=>resolve({result:{url:'/media/stale',mime_type:'audio/wav'}}));await tick();
 assert.equal(document.querySelector('audio'),null);assert.ok(b.calls.some(c=>c.operation==='ClosePlayback'&&c.url==='/media/stale'));await unmount();
});

test('concurrent same-source Explore seeks share a preparation and apply the latest source time',async()=>{
 const b=mock(),operate=b.Operate,verify=[];
 const second={...row,id:'cue:second',text:'Later statement',source_start_us:'4200000',seek_seconds:4.2};
 b.Operate=async request=>{const response=await operate(request);if(request.operation==='timeline.recording')response.result={items:[row,second],total:2};return response};
 let finish;
 b.Playback=async(...args)=>{b.calls.push({operation:'Playback',args});return new Promise(resolve=>{finish=resolve})};
 b.VerifyPlayback=async url=>{verify.push(url);return {result:{valid:true}}};
 await mount(b);
 try {
  await click('Saved Queries');await click('Run current query');await click('Inspect source');
  const play=[...document.querySelectorAll('button')].filter(x=>x.textContent==='Play from source');
  await act(async()=>{play[0].click();play[1].click()});
  assert.equal(b.calls.filter(x=>x.operation==='Playback').length,1);
  await act(async()=>finish({result:{url:'/media/shared',mime_type:'audio/wav',timeline_offset_seconds:0.2}}));
  const audio=document.querySelector('audio');
  Object.defineProperty(audio,'readyState',{value:2});
  await act(async()=>audio.dispatchEvent(new Event('loadedmetadata',{bubbles:true})));
  assert.equal(audio.currentTime,4);
  await act(async()=>play[0].click());await tick();
  assert.equal(audio.currentTime,1.8);
  assert.equal(document.querySelector('audio'),audio);
  assert.deepEqual(verify,['/media/shared']);
  assert.equal(b.calls.filter(x=>x.operation==='Playback').length,1);
  let paused=false;
  audio.pause=()=>{paused=true};
  b.VerifyPlayback=async()=>({error:{code:'conflict',message:'Current recording changed.'}});
  await act(async()=>play[0].click());await tick();
  assert.equal(paused,true);
  assert.equal(document.querySelector('audio'),null);
  assert.match(document.querySelector('[role=alert]').textContent,/Refresh current results/);
  assert.equal(b.calls.filter(x=>x.operation==='Playback').length,1);
 } finally {await unmount()}
 assert.deepEqual(b.calls.filter(x=>x.operation==='ClosePlayback').map(x=>x.url),['/media/shared']);
});


test('CLI saved definitions keep all advanced fields when run, saved or edited in the compact editor',async()=>{
 const b=mock(),operate=b.Operate;
 const advanced={title:'Advanced CLI query',definition:{mode:'normalized',operation:'evidence-traverse',filters:{text:'original',media_ids:[mid,qid],speaker_ids:[mid,qid],entity_ids:['cue:one'],concept_ids:[qid],recording_dates:{from:'2026-01-01',through:'2026-12-31',timezone:'America/New_York',include_undated:true},source_interval:{start_us:1000,end_us:9000}},traversal:{direction:'in',max_depth:4,relationship_types:['cites','maps-to']},order_by:[{field:'source_start_us',direction:'desc'},{field:'id',direction:'asc'}],pagination:{limit:37}}};
 b.Operate=async r=>{
  if(r.operation==='query.list')return {workspace_id:wid,result:{items:[{query_id:qid,title:advanced.title}]}};
  if(r.operation==='query.show')return {workspace_id:wid,result:{items:[{...advanced,query_id:qid,revision:1}]}};
  return operate(r);
 };
 await mount(b);await click('Saved Queries');await fill('Saved query',qid);
 await click('Run current query');assert.deepEqual(b.calls.filter(r=>r.operation==='query.run').at(-1).data,advanced);
 await click('Save query version');assert.deepEqual(b.calls.filter(r=>r.operation==='query.save').at(-1).data.query,advanced);
 await fill('Words or terms','edited');await fill('Relationship depth','6');await click('Run current query');
 const edited=structuredClone(advanced);edited.definition.filters.text='edited';edited.definition.traversal.max_depth=6;
 assert.deepEqual(b.calls.filter(r=>r.operation==='query.run').at(-1).data,edited);
 await fill('Media ID filter',qid);await click('Run current query');edited.definition.filters.media_ids=[qid];assert.deepEqual(b.calls.filter(r=>r.operation==='query.run').at(-1).data,edited);
 await unmount();
});

 test('query continuation retains edge-only pages and accumulated relationship counts',async()=>{
 const b=mock(),operate=b.Operate;let page=0;
 b.Operate=async r=>{if(r.operation!=='query.run')return operate(r);b.calls.push(r);page++;return {workspace_id:wid,result:page===1?{items:[row],edges:[],total:2,total_edges:1,next_cursor:'second'}:page===2?{items:[{id:'speaker:'+qid,kind:'speaker',label:'Later endpoint'}],edges:[],total:2,total_edges:1,next_cursor:'edges'}:{items:[],edges:[{id:'cross-page',from:row.id,to:'speaker:'+qid,kind:'maps-to'}],total:2,total_edges:1}}};
 await mount(b);await click('Saved Queries');await fill('Search operation','graph-view');await click('Run current query');await click('Load more query results');await click('Load more query results');
 assert.match(document.body.textContent,/2 of 2 matching rows loaded/);assert.match(document.body.textContent,/0 of 1 relationships not yet loaded/);assert.equal(b.calls.filter(c=>c.operation==='query.run').at(-1).data.definition.pagination.cursor,'edges');assert.ok(![...document.querySelectorAll('button')].some(b=>b.textContent==='Load more query results'));await unmount();
 });
