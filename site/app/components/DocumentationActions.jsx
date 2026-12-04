// SPDX-License-Identifier: Apache-2.0
import { versionPath } from '../../lib/docs.mjs';
import { releaseDownloads } from '../../lib/release-status.mjs';

export default function DocumentationActions({ entry, slug, current }) {
  if (current && slug === 'cli' && entry.status !== 'specification') {
    return (
      <section aria-label="Get started with the CLI">
        <p><strong>Check your installed CLI.</strong> Run <code>insonic version</code> and use <code>insonic --help</code> for its commands.</p>
        <p>
          Phrase search and timed playback use the recording's transcript. <a href={versionPath(entry.version, 'ingestion') + '#transcript-and-embedded-admission'}>Import a timed transcript or use embedded subtitles</a>
          {' '}or <a href={versionPath(entry.version, 'processing-setup')}>generate a transcript with local transcription</a>.
          {' '}Once the transcript is ready, <a href="#everyday-library-use">follow the everyday search steps</a>.
        </p>
      </section>
    );
  }

  const desktop = current && slug === 'desktop';
  if (entry.status !== 'released' || (slug !== 'windows-installation' && !desktop)) return null;

  const [windows, linux] = releaseDownloads(entry.version);
  if (slug === 'windows-installation' && !windows.setup) return null;
  return (
    <nav className="product-actions" aria-label="Downloads for this release">
      {windows.setup && <a className="button" href={windows.setup}>Download Windows setup EXE</a>}
      {desktop && <a className="button" href={linux.desktop}>Download Linux Desktop + CLI tar.gz</a>}
    </nav>
  );
}
