# Try the local dialogue preset

Use a library with compatible, registered Faster-Whisper and pyannote models.
The measured configuration uses Whisper Large v3 and Community-1. The
template takes the model references you select and uses the default local
device policy. Find the references with `insonic models list`.

In PowerShell, generate and save a pipeline using those references.

```powershell
$draft = (insonic pipelines template local-dialogue WHISPER_MODEL PYANNOTE_MODEL) -join "`n"
$pipeline = $draft | ConvertFrom-Json
$draft | Set-Content -Encoding utf8NoBOM -LiteralPath './local-dialogue.json'
insonic pipelines set $pipeline.pipeline.id --input './local-dialogue.json'
insonic pipelines inspect $pipeline.pipeline.id
```

This recipe uses three-minute cores with up to two seconds of context
on each side, one active window, and diarization batch one.
Elect the saved pipeline for new imports
or a `recordings process` request. Complete windows remain checkpoints if
processing is interrupted. Retrying an incomplete window can process its
three-minute core and overlap again. Speaker labels represent a
voice within a window. Use the existing mapping command to associate
evidence from separate windows with the same known person.

In the desktop Library, find the template's saved configuration in the
existing pipeline selector. Use inspection to check the named model and
worker requirements.
