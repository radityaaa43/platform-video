import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { PromptPanel, PromptRow } from "./character-prompts";

const option4 = {
  templateId: "step01.option4",
  version: 1,
  step: "01",
  model: "gpt-image-2.6-sunburst",
  settings: "Gambar 1: potret karakter yang ada · 3:4, 2K (1536×2048) · quality medium · 1 output",
  text: "Natural front-facing selfie photo taken on an iPhone 15 Pro of a man with human-like skin.",
};
const voice = { ...option4, templateId: "step04.voice", step: "04", model: "Claude (vision)", settings: "Input: master portrait final.", text: 'Create a voice prompt for the ElevenLabs "Design Voice" feature.' };

const render = (prompts?: (typeof option4)[]) => renderToStaticMarkup(<PromptPanel prompts={prompts} />);

describe("PromptPanel", () => {
  it("keeps the filled prompts folded, with their count, until a reader opens them", () => {
    const html = render([option4, voice]);
    expect(html).toContain("Prompt Template SOP");
    expect(html).toContain("Prompt siap disalin (2)");
    expect(html).toContain('aria-expanded="false"');
    expect(html).not.toContain("step01.option4@1");
    expect(html).not.toContain("of a man with human-like skin.");
  });

  it("asks for the subject and pronouns while there is nothing to fill", () => {
    expect(render([])).toContain("Isi subjek dan kata ganti agar Prompt Template terisi.");
  });

  it("renders nothing when the API leaves prompts out, as it does for Client roles", () => {
    expect(render(undefined)).toBe("");
  });
});

describe("PromptRow", () => {
  it("shows a filled prompt with its SOP step, template, model, settings and a copy action", () => {
    const html = renderToStaticMarkup(<PromptRow p={option4} />);
    expect(html).toContain("Langkah 01");
    expect(html).toContain("step01.option4@1");
    expect(html).toContain("gpt-image-2.6-sunburst");
    expect(html).toContain("3:4, 2K (1536×2048) · quality medium");
    expect(html).toContain("of a man with human-like skin.");
    expect(html).toContain('aria-label="Salin prompt step01.option4@1"');
    expect(renderToStaticMarkup(<PromptRow p={voice} />)).toContain("Create a voice prompt for the ElevenLabs &quot;Design Voice&quot; feature.");
  });
});
