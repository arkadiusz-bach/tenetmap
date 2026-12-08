import React from 'react';
import { Boxes, FileText, Pin, Scissors } from 'lucide-react';
import Markdown from '../Markdown.jsx';
import { Chip } from '../shell/Page.jsx';
import { t } from '../i18n.mjs';
import { artifactKindName, categoryName, digestParts, isHandoff, noteByline, pageKindName } from './notes.mjs';
import './notes.css';

// What an agent is handed with a task or a map element (the knowledge key of get_task, claim_task and
// get_element_context), exactly as the server chose and bounded it: the handoffs, the other notes (each marked when
// the server cut its content), the wiki pages and the artifacts, in the server's order. Nothing is chosen again here.
//
//   <KnowledgeDigest knowledge onOpenNote? onOpenPage? onOpenArtifact? />
//
// knowledge: {notes?, pages?, artifacts?} of GET /api/atlas/knowledge. onOpenNote(note) opens the note where it can be
// corrected, onOpenPage(slug) the wiki page, onOpenArtifact(slug) the artifact; without them the titles are text.
export function KnowledgeDigest({ knowledge, onOpenNote, onOpenPage, onOpenArtifact }) {
  const parts = digestParts(knowledge);
  const now = Date.now();
  const notes = (list) => list.map((note, index) => <DigestNote key={(note.id || '') + ' ' + index} note={note} now={now} onOpen={onOpenNote} />);
  return (
    <>
      {parts.handoffs.length > 0 && (
        <DigestPart title={t('Handoffs')} count={parts.handoffs.length}>{notes(parts.handoffs)}</DigestPart>
      )}
      {parts.notes.length > 0 && <DigestPart title={t('Notes')} count={parts.notes.length}>{notes(parts.notes)}</DigestPart>}
      {parts.pages.length > 0 && (
        <DigestPart title={t('Pages')} count={parts.pages.length}>
          {parts.pages.map((page, index) => (
            <li key={(page.slug || '') + ' ' + index} className="nt-ref">
              <div className="nt-ref-head">
                <FileText size={13} aria-hidden="true" />
                <Title text={page.title || page.slug} hint={t('Open the wiki page')} onOpen={onOpenPage && page.slug ? () => onOpenPage(page.slug) : null} />
                <span className="nt-ref-kind">{pageKindName(page.kind)}</span>
              </div>
              {page.summary && <p className="nt-ref-summary">{page.summary}</p>}
            </li>
          ))}
        </DigestPart>
      )}
      {parts.artifacts.length > 0 && (
        <DigestPart title={t('Artifacts')} count={parts.artifacts.length}>
          {parts.artifacts.map((artifact, index) => (
            <li key={(artifact.slug || '') + ' ' + index} className="nt-ref">
              <div className="nt-ref-head">
                <Boxes size={13} aria-hidden="true" />
                <Title text={artifact.title || artifact.slug} hint={t('Open the artifact')}
                  onOpen={onOpenArtifact && artifact.slug ? () => onOpenArtifact(artifact.slug) : null} />
                <span className="nt-ref-kind">
                  {artifactKindName(artifact.kind)}
                  {artifact.version > 0 && ' · ' + t('version {version}', { version: artifact.version })}
                </span>
              </div>
            </li>
          ))}
        </DigestPart>
      )}
    </>
  );
}

function DigestPart({ title, count, children }) {
  return (
    <section className="nt-part">
      <h5 className="nt-part-title">
        {title} <span className="nt-group-count">{count}</span>
      </h5>
      <ul className="nt-digest">{children}</ul>
    </section>
  );
}

function Title({ text, hint, onOpen }) {
  if (!onOpen) return <span className="nt-item-title">{text}</span>;
  return (
    <button type="button" className="nt-item-title" title={hint} onClick={onOpen}>
      {text}
    </button>
  );
}

// One note as the agent gets it. Its content is untrusted text from agents and people: the app's safe Markdown only.
function DigestNote({ note, now, onOpen }) {
  const handoff = isHandoff(note);
  const byline = noteByline(note, now);
  return (
    <li className={'nt-item' + (handoff ? ' handoff' : '')}>
      <div className="nt-item-head">
        {!handoff && <span className="nt-cat">{categoryName(note.category)}</span>}
        <Title text={note.title || note.id} hint={t('Open the note in the memory')} onOpen={onOpen ? () => onOpen(note) : null} />
        {note.pinned && <Chip tone="accent" icon={Pin} title={t('Handed to every agent of the project')}>{t('pinned')}</Chip>}
        {note.truncated && (
          <Chip tone="warn" icon={Scissors} title={t('The agent gets only the start of this note; the whole note is in the memory.')}>
            {t('truncated')}
          </Chip>
        )}
      </div>
      <Markdown className="nt-content">{note.content}</Markdown>
      {byline.line && <div className="nt-item-meta">{byline.line}</div>}
    </li>
  );
}
