import { describe, expect, it } from "vitest";
import { buildFilenameMetadataCandidates } from "./filenameMetadata";

describe("buildFilenameMetadataCandidates", () => {
  it("offers author-first first for a standard Author - Title filename", () => {
    const candidates = buildFilenameMetadataCandidates("Brian Staveley - The Last Mortal Bond.epub");

    expect(candidates).toHaveLength(2);
    expect(candidates[0]).toMatchObject({
      id: "author-first",
      author: "Brian Staveley",
      title: "The Last Mortal Bond",
      recommended: true,
    });
    expect(candidates[1]).toMatchObject({
      id: "title-first",
      author: "The Last Mortal Bond",
      title: "Brian Staveley",
      recommended: false,
    });
  });

  it("recognizes title-first filenames when the trailing side looks like an author", () => {
    const candidates = buildFilenameMetadataCandidates("The Last Mortal Bond - Brian Staveley.epub");

    expect(candidates[0]).toMatchObject({
      id: "title-first",
      author: "Brian Staveley",
      title: "The Last Mortal Bond",
      recommended: true,
    });
  });

  it("uses existing metadata to order the matching interpretation first", () => {
    const candidates = buildFilenameMetadataCandidates(
      "Brian Staveley - The Last Mortal Bond.epub",
      "",
      "The Last Mortal Bond"
    );

    expect(candidates[0]).toMatchObject({
      id: "author-first",
      author: "Brian Staveley",
      title: "The Last Mortal Bond",
    });
  });

  it("normalizes underscore-separated IRC filenames", () => {
    const candidates = buildFilenameMetadataCandidates("Brian_Staveley_-_The_Last_Mortal_Bond.epub");

    expect(candidates[0]).toMatchObject({
      author: "Brian Staveley",
      title: "The Last Mortal Bond",
    });
  });

  it("accepts separators with whitespace on only one side", () => {
    const candidates = buildFilenameMetadataCandidates("Brian Staveley- The Last Mortal Bond.epub");

    expect(candidates[0]).toMatchObject({
      author: "Brian Staveley",
      title: "The Last Mortal Bond",
    });
  });

  it("accepts em-dash separators without splitting hyphenated words", () => {
    const candidates = buildFilenameMetadataCandidates("Brian Staveley — The Last Mortal-Bond.epub");

    expect(candidates[0]).toMatchObject({
      author: "Brian Staveley",
      title: "The Last Mortal-Bond",
    });
  });

  it("keeps later dash-separated segments in the title", () => {
    const candidates = buildFilenameMetadataCandidates(
      "Brian Staveley - Chronicle of the Unhewn Throne 3 - The Last Mortal Bond.epub"
    );

    expect(candidates[0]).toMatchObject({
      author: "Brian Staveley",
      title: "Chronicle of the Unhewn Throne 3 - The Last Mortal Bond",
    });
  });

  it("offers a title-only fallback when there is no separator", () => {
    const candidates = buildFilenameMetadataCandidates("The Last Mortal Bond.epub");

    expect(candidates).toEqual([
      expect.objectContaining({
        id: "title-only",
        author: "",
        title: "The Last Mortal Bond",
      }),
    ]);
  });

  it("hides all interpretations when current metadata already matches the filename", () => {
    const candidates = buildFilenameMetadataCandidates(
      "Brian Staveley - The Last Mortal Bond.epub",
      "Brian Staveley",
      "The Last Mortal Bond"
    );

    expect(candidates).toEqual([]);
  });

  it("does not call ambiguous name-like splits a best guess", () => {
    const candidates = buildFilenameMetadataCandidates("John Smith - Jane Doe.epub");

    expect(candidates).toHaveLength(2);
    expect(candidates.every((candidate) => !candidate.recommended)).toBe(true);
  });

  it("still offers interpretations when populated metadata differs from the filename", () => {
    const candidates = buildFilenameMetadataCandidates(
      "Brian Staveley - The Last Mortal Bond.epub",
      "Wrong Author",
      "Wrong Title"
    );

    expect(candidates).toHaveLength(2);
  });
});
