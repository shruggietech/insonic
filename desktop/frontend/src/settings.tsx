// SPDX-License-Identifier: Apache-2.0
import { useEffect, useRef, useState, type ReactNode } from 'react';
import {
  Actions,
  Area,
  Button,
  Card,
  Check,
  Facts,
  Input,
  Select,
  Table,
} from './components';
import { Client, result, RuntimeError, StaleResponse, type Obj } from './client';
import { uuid } from './forms';
import { Pager, Pipelines, type Run } from './screens';
import { settingsViews, type SettingsView } from './desktop-routes';
import { SpeakerModels } from './speaker-models';
import { helpTopics, type HelpTopic } from './help';
import { JobStatus } from './job-status';
import { ModelSettings } from './model-settings';
import {BackendSetup} from './backend-setup';
import {Workers} from './workers';
type Props = {
  client: Client;
  run: Run;
  appearance: (value: Obj) => void;
  onWorkspace?: (value: Obj) => void;
  onSetup?: () => void;
  openJob?: (id: string, origin: HTMLElement) => void;
  active: boolean;
  view: SettingsView;
  onView: (view: SettingsView) => void;
  speakerModel?: { speakerID: string; versionID?: string };
  openPerson?: (id: string, origin: HTMLElement) => void;
  openHelp: (topic: HelpTopic, origin: HTMLElement) => void;
};
type Section = 'appearance' | 'media_tools' | 'processing_tools';
const sectionNames: Record<Section, string> = {
  appearance: 'appearance',
  media_tools: 'media tools',
  processing_tools: 'processing tools',
};
const settingsHelp: Record<SettingsView, HelpTopic> = {
  appearance: 'desktop',
  storage: 'storage',
  processing: 'pipelines',
  models: 'models',
  credentials: 'secrets',
};
function ToolFields({
  label,
  tool,
  setTool,
}: {
  label: string;
  tool: Obj;
  setTool: (tool: Obj) => void;
}) {
  return (
    <fieldset>
      <legend>{label}</legend>
      <Input
        label={`${label} executable path`}
        value={tool.path ?? tool.executable ?? ''}
        onChange={(v) =>
          setTool({
            ...tool,
            ...(label === 'Cueson' ? { executable: v } : { path: v }),
          })
        }
      />
      <Input
        label={`${label} SHA-256`}
        value={tool.sha256 ?? tool.executable_sha256 ?? ''}
        onChange={(v) =>
          setTool({
            ...tool,
            ...(label === 'Cueson' ? { executable_sha256: v } : { sha256: v }),
          })
        }
      />
      {['ffprobe', 'ffmpeg', 'exiftool'].includes(label) && (
        <Input
          label={`${label} version`}
          value={tool.version ?? ''}
          onChange={(v) => setTool({ ...tool, version: v })}
        />
      )}
    </fieldset>
  );
}
export function Settings({
  client, run, appearance, onWorkspace, onSetup, openJob, active, view, onView,
  speakerModel, openPerson, openHelp,
}: Props) {
  const [modelJob, setModelJob] = useState<{ id: string; work: Obj }>();
  const [conflicts, setConflicts] = useState<Partial<Record<Section, boolean>>>({});
  const [settingsStatus, setSettingsStatus] = useState<Partial<Record<Section, string>>>({});
  const saving = useRef<Section | undefined>(undefined);
  const [savingSection, setSavingSection] = useState<Section>();
  const [visitedModels, setVisitedModels] = useState(view === 'models');
  const [settings, setSettings] = useState<Obj>(),
    [mediaTools, setMediaTools] = useState<Obj>({}),
    [processingTools, setProcessingTools] = useState<Obj>({}),
    [theme, setTheme] = useState('system'),
    [motion, setMotion] = useState(false);
  const [mediaRaw, setMediaRaw] = useState(''),
    [processingRaw, setProcessingRaw] = useState('');
  const [mediaOverride, setMediaOverride] = useState(false),
    [processingOverride, setProcessingOverride] = useState(false);
  const [credentialID, setCredentialID] = useState(''),
    [secret, setSecret] = useState(''),
    [passphrase, setPassphrase] = useState(''),
    [backend, setBackend] = useState(''),
    [credentialState, setCredentialState] = useState<Obj>();
  const [models, setModels] = useState<Obj>({ items: [] }),
    [model, setModel] = useState<Obj>(),
    [modelName, setModelName] = useState(''),
    [modelVersion, setModelVersion] = useState(''),
    [upstream, setUpstream] = useState(''),
    [license, setLicense] = useState(''),
    [capability, setCapability] = useState('transcription'),
    [fileRole, setFileRole] = useState('weights'),
    [fileURL, setFileURL] = useState(''),
    [fileHash, setFileHash] = useState(''),
    [fileLocalHTTP,setFileLocalHTTP]=useState(false),
    [fileSize, setFileSize] = useState('0'),
    [files, setFiles] = useState<Obj[]>([]);
  const [modelCompatibility,setModelCompatibility]=useState('');
  const modelsRead = useRef(0);
  const loadModels = async (afterID?: string) => {
    const token = ++modelsRead.current;
    const page = await client.call('models.list', '', { limit: 25, ...(afterID ? { after_id: afterID } : {}) });
    if (token === modelsRead.current) setModels(page);
  };
  const load = async (section?: Section) => {
    const s = await client.call('settings.show');
    if (section) {
      setSettings(previous => previous ? {
        ...previous, sections: { ...previous.sections, [section]: s.sections[section] },
      } : s);
    } else {
      setSettings(s);
      setBackend(['native', 'vault', 'session'].includes(s.credentials?.backend) ? s.credentials.backend : '');
    }
    const mediaExplicit = s.sections.media_tools.origin !== 'package';
    const processingExplicit = s.sections.processing_tools.origin !== 'package';
    const media = mediaExplicit ? (s.sections.media_tools.value ?? {}) : {};
    const processing = processingExplicit
      ? (s.sections.processing_tools.value ?? {})
      : {};
    const mediaEditor = {
      ...media,
      kind: 'media-tools',
      schema_version: '1.8.0',
    };
    const processingEditor = {
      ...processing,
      kind: 'processing-tools',
      schema_version: '1.8.0',
    };
    if (!section || section === 'media_tools') {
      setMediaOverride(mediaExplicit);
      setMediaRaw(JSON.stringify(mediaEditor, null, 2));
      setMediaTools(mediaEditor);
    }
    if (!section || section === 'processing_tools') {
      setProcessingOverride(processingExplicit);
      setProcessingRaw(JSON.stringify(processingEditor, null, 2));
      setProcessingTools(processingEditor);
    }
    const a = s.sections.appearance.value ?? {
      theme: 'system',
      reduced_motion: false,
    };
    if (!section || section === 'appearance') {
      setTheme(a.theme);
      setMotion(a.reduced_motion);
      appearance(a);
    }
  };
  useEffect(() => {
    if (active && !settings) run(load);
  }, [active, client.workspace]);
  useEffect(() => {
    if (active && view === 'models') {
      setVisitedModels(true);
      run(() => loadModels());
    }
  }, [active, view, client.workspace]);
  useEffect(() => {
    if (!active || view !== 'credentials') {
      setSecret('');
      setPassphrase('');
    }
  }, [active, view]);
  const save = async (section: Section, value: Obj | null) => {
    if (saving.current || conflicts[section]) return;
    if (
      value !== null &&
      ((section === 'media_tools' && !mediaOverride) ||
        (section === 'processing_tools' && !processingOverride))
    )
      return;
    const revision = settings?.sections[section]?.revision;
    if (typeof revision !== 'string' || !/^[a-f0-9]{64}$/.test(revision))
      throw new Error('Wait for current settings to finish loading before saving.');
    saving.current = section;
    setSavingSection(section);
    setSettingsStatus(previous => ({ ...previous, [section]: undefined }));
    let committed = false;
    try {
      await client.call('settings.set', '', { section, revision, value });
      committed = true;
      await load(section);
      setSettingsStatus(previous => ({ ...previous, [section]: 'Saved.' }));
    } catch (error) {
      if (committed || error instanceof StaleResponse || error instanceof RuntimeError && error.code === 'conflict') {
        setConflicts(previous => ({ ...previous, [section]: true }));
        setSettingsStatus(previous => ({ ...previous, [section]: committed
          ? 'Saved, but the latest settings could not be read.'
          : error instanceof StaleResponse ? 'The save outcome could not be confirmed.' : 'This section changed since you opened it.' }));
        return;
      }
      throw error;
    } finally {
      saving.current = undefined;
      setSavingSection(undefined);
    }
  };
  const sectionFeedback = (section: Section) => <div>
    {settingsStatus[section] && <p role={conflicts[section] ? 'alert' : 'status'}>{settingsStatus[section]}</p>}
    {conflicts[section] && <>
      <p>Reload the latest values for this section, then reapply your changes. Other sections keep their edits.</p>
      <Button variant="secondary" onClick={() => run(async () => {
        await load(section);
        setConflicts(previous => ({ ...previous, [section]: false }));
        setSettingsStatus(previous => ({ ...previous, [section]: 'Latest values loaded.' }));
      })}>Reload {sectionNames[section]}</Button>
    </>}
  </div>;
  const credentials = async (action: string) => {
    if (
      action === 'select' &&
      (!settings || !backend || backend === settings.credentials?.backend)
    )
      return;
    if (
      !credentialID &&
      ['add', 'replace', 'delete', 'status'].includes(action)
    )
      throw new Error('Enter the credential reference ID.');
    const input = JSON.stringify({
      ...(secret ? { value: secret } : {}),
      ...(passphrase ? { passphrase } : {}),
    });
    try {
      setCredentialState(
        result(
          await client.bridge.Credential(
            action === 'select'
              ? ['select', backend]
              : action === 'unlock'
                ? ['unlock']
                : [action, credentialID],
            input,
          ),
        ),
      );
      if (action === 'select') {
        const current = await client.call('settings.show');
        setSettings(previous => previous ? { ...previous, credentials: current.credentials } : current);
      }
    } finally {
      setSecret('');
      setPassphrase('');
    }
  };
  const appearanceReady = /^[a-f0-9]{64}$/.test(settings?.sections.appearance?.revision ?? '');
  const panel = (id: SettingsView, children: ReactNode) => <section
    hidden={view !== id} aria-label={settingsViews.find(([key]) => key === id)?.[1]}>
    {children}
  </section>;
  return (
    <>
      <nav className="library-browse-nav" aria-label="Settings subsections">
        {settingsViews.map(([id, label]) => <Button key={id} variant={view === id ? 'primary' : 'ghost'}
          aria-current={view === id ? 'page' : undefined} onClick={() => onView(id)}>{label}</Button>)}
      </nav>
      <div className="view-toolbar settings-scope">
        <span>{view === 'appearance' ? 'Desktop appearance · saved with this library' : 'Applies to the selected library'}</span>
        <Button variant="secondary" onClick={event => openHelp(settingsHelp[view], event.currentTarget)}>
          Help with {helpTopics[settingsHelp[view]]}
        </Button>
      </div>
      {panel('appearance', <>
      <Card heading="Appearance">
        {settings?.sections.appearance.error && (
          <p role="alert">
            The saved appearance is invalid. Choose a theme and save to repair
            this section.
          </p>
        )}
        <Select
          label="Theme preference"
          value={theme}
          onChange={setTheme}
          options={['system', 'light', 'dark']}
          disabled={!appearanceReady || savingSection === 'appearance'}
        />
        <Check label="Reduce motion" value={motion} onChange={setMotion} disabled={!appearanceReady || savingSection === 'appearance'} />
        <Button
          disabled={!appearanceReady || !!savingSection || conflicts.appearance}
          onClick={() =>
            run(() => save('appearance', { theme, reduced_motion: motion }))
          }
        >
          Save appearance
        </Button>
        {sectionFeedback('appearance')}
      </Card>
      </>)}
      {panel('storage', <>
      {onSetup && <Card heading="Library setup"><Button onClick={onSetup}>Reopen setup</Button></Card>}
      <Card heading="Workspace adapters">
        <p>
          These are the selected runtime backends. Moving an established
          workspace between backends requires migration through the CLI.
        </p>
        <Facts value={settings?.profiles} />
        <p>{settings?.profile_configuration}</p>
      </Card>
      {active && view === 'storage' && <BackendSetup bridge={client.bridge} run={run} onConfigured={value => onWorkspace?.(value)} />}
      </>)}
      {panel('processing', <>
      {active && view === 'processing' && <Pipelines client={client} run={run} />}
      <Card heading="Media tools">
        <p>
          Explicit workspace tools override installed package defaults. Hashes
          identify selected bytes.
        </p>
        <Facts value={{ origin: settings?.sections.media_tools.origin }} />
        <details>
          <summary>Effective media tools</summary>
          <Facts value={settings?.sections.media_tools.value} />
        </details>
        <Check
          label="Edit explicit workspace media tools"
          value={mediaOverride}
          onChange={setMediaOverride}
        />
        <p>
          Installed defaults follow the current package location. Enter a
          complete explicit configuration to override them for this workspace.
          Changes take effect when you save. Reset removes the workspace
          override.
        </p>
        <fieldset disabled={!mediaOverride}>
          <legend>Explicit media tools</legend>
          {['ffprobe', 'ffmpeg', 'exiftool'].map((key) => (
            <ToolFields
              key={key}
              label={key}
              tool={mediaTools[key] ?? {}}
              setTool={(value) =>
                setMediaTools((old) => ({ ...old, [key]: value }))
              }
            />
          ))}
          <Button
            disabled={!mediaOverride || !settings}
            onClick={() => run(() => save('media_tools', mediaTools))}
          >
            Save media tools
          </Button>
        </fieldset>
        <Button
          variant="secondary"
          disabled={settings?.sections.media_tools.origin !== 'workspace'}
          onClick={() => run(() => save('media_tools', null))}
        >
          Reset media tools to installed defaults
        </Button>
        {sectionFeedback('media_tools')}
      </Card>
      {active && view === 'processing' && <Workers client={client} run={run} onApplied={() => load('processing_tools')} />}
      <details><summary>Advanced explicit processing tools</summary>
      <Card heading="Processing tools">
        <p>
          Configure local processing workers for this workspace. Weights are
          acquired separately. Choosing tools does not run inference.
        </p>
        <Facts value={{ origin: settings?.sections.processing_tools.origin }} />
        <details>
          <summary>Effective processing tools</summary>
          <Facts value={settings?.sections.processing_tools.value} />
        </details>
        <Check
          label="Edit explicit workspace processing tools"
          value={processingOverride}
          onChange={setProcessingOverride}
        />
        <p>
          Installed defaults follow the current package location. Enter a
          complete explicit configuration to override them for this workspace.
          Changes take effect when you save. Reset removes the workspace
          override.
        </p>
        <fieldset disabled={!processingOverride}>
          <legend>Explicit processing tools</legend>
          <ToolFields
            label="Cueson"
            tool={processingTools.cueson ?? {}}
            setTool={(value) =>
              setProcessingTools((old) => ({
                ...old,
                kind: 'processing-tools',
                schema_version: '1.8.0',
                cueson: value,
              }))
            }
          />
          {['ffmpeg', 'recognition_python', 'diarization_python', 'worker'].map(
            (key) => (
              <ToolFields
                key={key}
                label={key}
                tool={processingTools.processing?.[key] ?? {}}
                setTool={(value) =>
                  setProcessingTools((old) => ({
                    ...old,
                    kind: 'processing-tools',
                    schema_version: '1.8.0',
                    processing: { ...old.processing, [key]: value },
                  }))
                }
              />
            ),
          )}
          {[
            'threads',
            'timeout_ms',
            'max_input_bytes',
            'max_duration_us',
            'max_output_bytes',
          ].map((key) => (
            <Input
              key={key}
              label={`Processing ${key.replaceAll('_', ' ')}`}
              type="number"
              value={processingTools.processing?.[key] ?? 0}
              onChange={(value) =>
                setProcessingTools((old) => ({
                  ...old,
                  kind: 'processing-tools',
                  schema_version: '1.8.0',
                  processing: { ...old.processing, [key]: Number(value) },
                }))
              }
            />
          ))}
          <Button
            disabled={!processingOverride || !settings}
            onClick={() => run(() => save('processing_tools', processingTools))}
          >
            Save processing tools
          </Button>
        </fieldset>
        <Button
          variant="secondary"
          disabled={settings?.sections.processing_tools.origin !== 'workspace'}
          onClick={() => run(() => save('processing_tools', null))}
        >
          Reset processing tools to installed defaults
        </Button>
        <details>
          <summary>Advanced support-file configuration</summary>
          <p>
            Interpreter and support trees use versioned tool contracts.
            Executable, hash and resource settings are above.
          </p>
          <fieldset disabled={!mediaOverride}>
            <legend>Explicit media tool contract</legend>
            <Area
              label="Advanced media tool contract"
              value={mediaRaw}
              onChange={setMediaRaw}
            />
            <Button
              variant="secondary"
              disabled={!mediaOverride || !settings}
              onClick={() =>
                run(async () => {
                  await save('media_tools', JSON.parse(mediaRaw));
                })
              }
            >
              Validate and save advanced media tools
            </Button>
          </fieldset>
          <fieldset disabled={!processingOverride}>
            <legend>Explicit processing tool contract</legend>
            <Area
              label="Advanced processing tool contract"
              value={processingRaw}
              onChange={setProcessingRaw}
            />
            <Button
              variant="secondary"
              disabled={!processingOverride || !settings}
              onClick={() =>
                run(async () => {
                  await save('processing_tools', JSON.parse(processingRaw));
                })
              }
            >
              Validate and save advanced processing tools
            </Button>
          </fieldset>
        </details>
        {sectionFeedback('processing_tools')}
      </Card>
      </details>
      </>)}
      {panel('credentials', <>
      <Card heading="Credentials">
        <p>
          Only newly entered values travel through protected native input. Saved
          values are never returned.
        </p>
        <Select
          label="Credential backend"
          value={backend}
          onChange={setBackend}
          options={[
            { value: '', label: 'Read saved selection first' },
            'native',
            'vault',
            'session',
          ]}
        />
        <Button
          variant="secondary"
          disabled={
            !settings || !backend || backend === settings.credentials?.backend
          }
          onClick={() => run(() => credentials('select'))}
        >
          Select credential backend
        </Button>
        <Input
          label="Credential reference ID"
          value={credentialID}
          onChange={setCredentialID}
        />
        <Button variant="secondary" onClick={() => setCredentialID(uuid())}>
          Create reference ID
        </Button>
        <Input
          label="New credential value"
          type="password"
          value={secret}
          onChange={setSecret}
        />
        <Input
          label="Vault passphrase"
          type="password"
          value={passphrase}
          onChange={setPassphrase}
        />
        <Actions>
          {['add', 'replace', 'status', 'delete', 'unlock'].map((action) => (
            <Button
              key={action}
              variant={action === 'delete' ? 'destructive' : 'secondary'}
              onClick={() => run(() => credentials(action))}
            >
              {action === 'unlock'
                ? 'Unlock vault'
                : `${action[0].toUpperCase()}${action.slice(1)} credential`}
            </Button>
          ))}
        </Actions>
        {credentialState && <Facts value={credentialState} />}
      </Card>
      </>)}
      {panel('models', <>
      {visitedModels && <>
        <SpeakerModels key={speakerModel ? `${speakerModel.speakerID}:${speakerModel.versionID ?? ''}` : 'all'} client={client} run={run}
          initialSpeaker={speakerModel?.speakerID} initialVersion={speakerModel?.versionID}
          openPerson={openPerson} openJob={openJob} />
        <ModelSettings client={client} run={run} />
      </>}
      <Card heading="Downloaded models">
        <Button variant="secondary" onClick={() => run(() => loadModels())}>Refresh model installations</Button>
        <Table
          caption="Managed model installations"
          heads={['Name', 'Version', 'State', 'Actions']}
        >
          {models.items.map((m: Obj) => (
            <tr key={m.id}>
              <td>{m.name}</td>
              <td>{m.model_version}</td>
              <td>{m.state}</td>
              <td>
                <Actions>
                  <Button
                    variant="ghost"
                    onClick={() =>
                      run(async () => {
                        client.invalidate();
                        setModel(undefined);
                        setModel(await client.call('models.show', m.id));
                      })
                    }
                  >
                    Inspect model
                  </Button>
                  <Button
                    variant="secondary"
                    onClick={() =>
                      run(async () => {
                        setModel(await client.call('models.verify', m.id));
                      })
                    }
                  >
                    Verify model bytes
                  </Button>
                  <Button
                    variant="secondary"
                    onClick={() =>
                      run(async () => {
                        setModel(await client.call('models.materialize', m.id));
                      })
                    }
                  >
                    Materialize model
                  </Button>
                </Actions>
              </td>
            </tr>
          ))}
        </Table>
        <Pager
          next={models.next_id}
          load={() => run(() => loadModels(models.next_id))}
        />
        {model && <Facts value={model} />}
      </Card>
      <Card heading="Acquire a pinned model">
        <Input label="Model name" value={modelName} onChange={setModelName} />
        <Input
          label="Model version"
          value={modelVersion}
          onChange={setModelVersion}
        />
        <Input
          label="Upstream revision"
          value={upstream}
          onChange={setUpstream}
        />
        <Input label="Model license" value={license} onChange={setLicense} />
        <Select
          label="Model capability"
          value={capability}
          onChange={setCapability}
          options={['transcription', 'diarization']}
        />
        <Area label="Model compatibility JSON" value={modelCompatibility} onChange={setModelCompatibility}
          description="Optional explicit adapter, contract_version, architecture, runtime_format and sample_rates/channels. Omit to inspect an exact legacy role layout; declarations do not make unsupported architectures executable."/>
        <Input
          label="Model file role"
          value={fileRole}
          onChange={setFileRole}
        />
        <Input
          label="Model file source URL"
          value={fileURL}
          onChange={setFileURL}
        />
        <Input
          label="Model file SHA-256"
          value={fileHash}
          onChange={setFileHash}
        />
        <Check label="Model file uses explicit loopback HTTP" value={fileLocalHTTP} onChange={setFileLocalHTTP}/>
        <Input
          label="Model file byte size"
          type="number"
          value={fileSize}
          onChange={setFileSize}
        />
        <Button
          variant="secondary"
          onClick={() =>
            setFiles([
              ...files,
              {
                role: fileRole,
                url: fileURL,
                sha256: fileHash,
                size: Number(fileSize),
                ...(fileLocalHTTP?{local_http:true}:{}),
              },
            ])
          }
        >
          Add pinned file
        </Button>
        <Facts value={files} />
        <Button variant="secondary" onClick={() => setFiles([])}>
          Clear pinned files
        </Button>
        <Actions>
          {['acquire', 'register'].map((action) => (
            <Button
              key={action}
              onClick={() =>
                run(async () => {
                  const manifest = {
                    kind: 'base-model-manifest',
                    schema_version: '1.8.0',
                    name: modelName,
                    model_version: modelVersion,
                    upstream_revision: upstream,
                    license,
                    capabilities: [capability],
                    ...(modelCompatibility.trim()?{compatibility:JSON.parse(modelCompatibility)}:{}),
                    files,
                  };
                  const work = await client.call(`models.${action}`, '', { manifest });
                  const id = work.work_id ?? work.id;
                  if (id) setModelJob({ id, work: { kind: `models.${action}`, ...work } });
                  await loadModels();
                })
              }
            >
              {action === 'acquire'
                ? 'Download pinned model'
                : 'Register model manifest'}
            </Button>
          ))}
        </Actions>
        {modelJob && <>
          <JobStatus key={modelJob.id} client={client} id={modelJob.id} active={active && view === 'models'}
            accepted={modelJob.work} onSucceeded={() => run(() => loadModels())} />
          {openJob && <Button variant="secondary" onClick={event => openJob(modelJob.id, event.currentTarget)}>Open model job</Button>}
        </>}
        <p>
          Model weights download when you choose Download pinned model.
          Registering a manifest records its identity without downloading files.
        </p>
      </Card>
      </>)}
    </>
  );
}
