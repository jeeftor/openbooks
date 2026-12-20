export interface FilenameMetadataCandidate {
  id: "author-first" | "title-first" | "title-only";
  label: string;
  author: string;
  title: string;
  recommended: boolean;
}

function normalizedKey(value: string): string {
  return value.trim().replace(/\s+/g, " ").toLowerCase();
}

function stripExtension(filename: string): string {
  const base = filename.split(/[\\/]/).pop() ?? filename;
  const idx = base.lastIndexOf(".");
  return idx > 0 ? base.slice(0, idx) : base;
}

function cleanStem(filename: string): string {
  let stem = stripExtension(filename);

  stem = stem.replace(/_+/g, " ");

  stem = stem.replace(
    /\s*[\[(][^\])]*(?:epub|mobi|azw3?|pdf|retail|repack(?:ed)?|v\d+(?:\.\d+)?)[^\])]*[\])]\s*$/i,
    ""
  );

  return stem.replace(/\s+/g, " ").trim();
}

function hasCommaNamePattern(value: string): boolean {
  return /^[^,]+,\s*[^,]+$/.test(value.trim());
}

function hasInitialsPattern(value: string): boolean {
  return /(?:^|\s)(?:[A-Z]\.\s*){1,3}(?:[A-Z][a-z]+)?$/.test(value.trim());
}

function endsWithEtAl(value: string): boolean {
  return /\bet\s+al\.?$/i.test(value.trim());
}

function hasAuthorSuffix(value: string): boolean {
  return /\b(?:jr|sr|ii|iii|iv|md|phd)\.?$/i.test(value.trim());
}

function startsWithArticle(value: string): boolean {
  return /^(?:the|a|an)\s+/i.test(value.trim());
}

function looksNameLike(value: string): boolean {
  const words = value.trim().split(/\s+/).filter(Boolean);
  if (words.length < 2 || words.length > 4) return false;
  return words.every((word) => /^[\p{L}'’.-]+$/u.test(word));
}

function authorEvidence(value: string): number {
  let score = 0;
  if (hasCommaNamePattern(value)) score += 5;
  if (hasInitialsPattern(value)) score += 4;
  if (endsWithEtAl(value)) score += 5;
  if (hasAuthorSuffix(value)) score += 3;
  if (looksNameLike(value)) score += 1;
  return score;
}

function titleEvidence(value: string): number {
  let score = 0;
  if (startsWithArticle(value)) score += 3;
  if (value.includes(":")) score += 1;
  if (value.trim().split(/\s+/).length >= 4) score += 1;
  return score;
}

function splitStem(stem: string): string[] {
  return stem
    .split(/\s+[-–—]\s*|\s*[-–—]\s+/)
    .map((part) => part.trim())
    .filter(Boolean);
}

function sameValues(a: FilenameMetadataCandidate, b: FilenameMetadataCandidate): boolean {
  return normalizedKey(a.author) === normalizedKey(b.author) && normalizedKey(a.title) === normalizedKey(b.title);
}

function wouldChange(
  candidate: FilenameMetadataCandidate,
  currentAuthor: string,
  currentTitle: string
): boolean {
  const authorChanges = candidate.author !== "" && normalizedKey(candidate.author) !== normalizedKey(currentAuthor);
  const titleChanges = candidate.title !== "" && normalizedKey(candidate.title) !== normalizedKey(currentTitle);
  return authorChanges || titleChanges;
}

export function buildFilenameMetadataCandidates(
  filename: string,
  currentAuthor = "",
  currentTitle = ""
): FilenameMetadataCandidate[] {
  const stem = cleanStem(filename);
  if (!stem) return [];

  const parts = splitStem(stem);
  if (parts.length < 2) {
    const candidate: FilenameMetadataCandidate = {
      id: "title-only",
      label: "Use filename as title",
      author: "",
      title: stem,
      recommended: true,
    };
    return wouldChange(candidate, currentAuthor, currentTitle) ? [candidate] : [];
  }

  const first = parts[0];
  const last = parts[parts.length - 1];
  const restAfterFirst = parts.slice(1).join(" - ");
  const restBeforeLast = parts.slice(0, -1).join(" - ");

  const authorFirst: FilenameMetadataCandidate = {
    id: "author-first",
    label: "Use as Author — Title",
    author: first,
    title: restAfterFirst,
    recommended: false,
  };
  const titleFirst: FilenameMetadataCandidate = {
    id: "title-first",
    label: "Use as Title — Author",
    author: last,
    title: restBeforeLast,
    recommended: false,
  };

  let authorFirstScore = 0.5 + authorEvidence(first) + titleEvidence(restAfterFirst);
  let titleFirstScore = authorEvidence(last) + titleEvidence(restBeforeLast);

  const authorFirstMatchesExisting =
    normalizedKey(currentAuthor) === normalizedKey(authorFirst.author) ||
    normalizedKey(currentTitle) === normalizedKey(authorFirst.title);
  const titleFirstMatchesExisting =
    normalizedKey(currentAuthor) === normalizedKey(titleFirst.author) ||
    normalizedKey(currentTitle) === normalizedKey(titleFirst.title);

  if (normalizedKey(currentAuthor) === normalizedKey(authorFirst.author)) authorFirstScore += 5;
  if (normalizedKey(currentTitle) === normalizedKey(authorFirst.title)) authorFirstScore += 5;
  if (normalizedKey(currentAuthor) === normalizedKey(titleFirst.author)) titleFirstScore += 5;
  if (normalizedKey(currentTitle) === normalizedKey(titleFirst.title)) titleFirstScore += 5;

  const ordered = authorFirstScore >= titleFirstScore ? [authorFirst, titleFirst] : [titleFirst, authorFirst];
  const winnerIsAuthorFirst = ordered[0].id === "author-first";
  const winnerMatchesExisting = winnerIsAuthorFirst ? authorFirstMatchesExisting : titleFirstMatchesExisting;
  ordered[0].recommended = winnerMatchesExisting || Math.abs(authorFirstScore - titleFirstScore) >= 2;

  const unique: FilenameMetadataCandidate[] = [];
  for (const candidate of ordered) {
    if (!unique.some((existing) => sameValues(existing, candidate))) unique.push(candidate);
  }
  const alreadyMatchesFilename = unique.some(
    (candidate) =>
      normalizedKey(candidate.author) === normalizedKey(currentAuthor) &&
      normalizedKey(candidate.title) === normalizedKey(currentTitle)
  );
  if (alreadyMatchesFilename) return [];

  return unique.filter((candidate) => wouldChange(candidate, currentAuthor, currentTitle));
}
