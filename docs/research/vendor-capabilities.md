# Vendor API capabilities for the SOP

Research date: 2026-12-20. Purpose: check the vendor API facts behind the SOP before the spec is
written. Primary sources only (official API reference, official model pages, official OpenAPI
schemas). Each claim is followed by its source. "Not found" means not found in primary sources.
This note extends [provider-apis.md](provider-apis.md) (HeyGen and ElevenLabs, 2026-12-13); the
claims repeated here were checked again on the cited pages.

## 1. OpenAI Images API (`gpt-image-2`)

**Lifecycle: the model is deprecated, read this first**
- `gpt-image-2` and `gpt-image-2-2026-04-21` are **Deprecated**, shutdown **Feb 10, 2027**,
  notice dated Nov 10, 2026. The recommended replacements are `gpt-image-2.6-sunburst` and
  `gpt-image-2.6-flare`. [O1]
- The model page lists both IDs (the alias and the dated snapshot) and labels them Deprecated. [O2]
- In the current reference, the `model` enum lists only the 2.5 and 2.6 Sunburst/Flare IDs, but the
  field is typed "string or enum", and the `size` text names `gpt-image-2` as still supported until
  its shutdown. The edits default is `gpt-image-2.6-sunburst`. [O3][O4]

**`POST /v1/images/edits`** [O3]
- `images`: array, `minItems 1`, `maxItems 16`, each `{file_id}` or `{image_url}`. `image_url` is
  "a fully qualified URL or base64-encoded data URL", maxLength 20,971,520. "For a standard edit,
  you can provide up to 16 images as URLs, base64 data URLs, or file IDs."
- Multipart file upload works through the SDKs: the guide passes `image=` file objects to
  `client.images.edit`. [O5] The exact multipart field name for several images (`image[]`) was
  not confirmed on the reference page.
- `input_fidelity` (`high`/`low`) is a "legacy control… Omit it for GPT Image 2 and later." [O3]
  For `gpt-image-2`, "the API doesn't allow changing it because the model processes every image
  input at high fidelity automatically". This raises the input image tokens. [O5]
- `n`: integer 1–10, default 1. [O3]
- `output_format`: `png` (default), `webp`, `jpeg`, `gif`, `svg`; `output_compression` 0–100 for
  jpeg/webp. The response carries `data[].b64_json`; `url` is "Unsupported for GPT image models". [O3]
- `quality` for `gpt-image-2`: `low`, `medium`, `high`, `auto` (default). The 2.5/2.6 models add
  `xhigh` and `max`. [O5]
- A mask is applied to the first image when several are given. [O5]
- `previous_request_id` continues a stored edit (new feature; the response has
  `encrypted_edit_state`). [O3]

**Sizes for `gpt-image-2`** [O5][O3]
- Any `WIDTHxHEIGHT` that meets these rules: max edge ≤ 3840 px; both edges multiples of 16; long:short
  ratio ≤ 3:1; total pixels 655,360–8,294,400.
- Listed "popular sizes" include `1024x1536` (portrait), `2048x2048` (2K square),
  `2048x1152` (2K landscape), `2160x3840` (4K portrait), `auto`.
- Derived (my arithmetic against those rules, not a listed size): 3:4 at 2K = `1536x2048`
  (3,145,728 px); 9:16 at 2K = `1152x2048` (2,359,296 px). Both are valid.
- The replacement 2.6 Sunburst/Flare accepts the same custom-size rules; for 2.5, sizes above
  `2560x1440` are experimental. [O3]

**`POST /v1/images/generations`** [O4]
- Same `size` rules and text as edits; `prompt` max 32,000 characters; `background`
  `transparent|opaque|auto`. The guide shows `n` for multiple images in one request. [O5]

**Request IDs, idempotency, cost**
- Every response has an `x-request-id` header; also `openai-processing-ms` and rate-limit headers. [O6]
- Idempotency key: not found in primary sources (not in the API overview or the images reference).
- The response `usage` has `input_tokens`, `input_tokens_details{image_tokens,text_tokens}`,
  `output_tokens`, `output_tokens_details{image_tokens,text_tokens}` and `total_tokens`. [O3] Cost =
  text input + image input tokens + image output tokens. [O5]
- Price table for `gpt-image-2` per image (output only): Medium 1024×1536 $0.041, High
  $0.165, Low $0.005. [O5] The current pricing page lists only the 2.6 models: image input $8,
  image output $30, text input $5 per 1M tokens. [O7] Per-token rates for `gpt-image-2` itself:
  not found on the current pricing page.
- Cached input pricing does not apply to direct Images API calls. [O5]

**Data**
- "data sent to the OpenAI API is not used to train or improve OpenAI models (unless you explicitly
  opt in)". [O8]
- `/v1/images/generations` and `/v1/images/edits`: abuse-monitoring retention 30 days, no
  application state, Zero Data Retention eligible "with limitations". With ZDR, `gpt-image-2`
  covers generations only, while 2.6 Sunburst/Flare cover generations and edits. Image inputs are
  scanned for CSAM and kept for review if flagged, even under ZDR. [O8]

## 2. ElevenLabs

**Text to speech `POST /v1/text-to-speech/{voice_id}`** [E1]
- `model_id` default `eleven_multilingual_v2`. `language_code` (ISO 639-1) "used to enforce a
  language… If the model does not support the provided language code, it will be ignored. This
  parameter is not supported for multilingual_v2 models."
- `output_format` (query) default `mp3_44100_128`; it includes `pcm_8000…48000` and
  `wav_8000/16000/22050/24000/32000/44100/48000`. "PCM and WAV formats with 44.1kHz sample rate
  requires… Pro tier or above."
- `enable_logging=false` selects zero-retention mode (Enterprise only). `seed` is best effort.
- Indonesian (`id`) is listed for `eleven_v4`, `eleven_v4_turbo`, `eleven_v3`,
  `eleven_v3_conversational`, `eleven_multilingual_v2` and `eleven_flash_v2_5`. [E2]
- Character limit per request: v4 100,000; v3 5,000; multilingual_v2 10,000; flash_v2_5 40,000. [E2]
- Response headers `character-cost`, `request-id`, `x-trace-id`. [E3]
- Idempotency key for TTS: not found (as in provider-apis.md).

**Voice Design `POST /v1/text-to-voice/design`** [E4]
- Required: `voice_description` (string). Length limits for it: not found on the reference page.
- `model_id`: `eleven_multilingual_ttv_v2` (default), `eleven_ttv_v3`, `eleven_ttv_v4`.
- `text`: optional, "has to be between 100 and 1000" characters; `auto_generate_text` (bool,
  default false).
- `loudness`: double, default 0.5, -1…1 (0 ≈ -24 LUFS); **not supported with `eleven_ttv_v4`**.
- `guidance_scale`: double, default 5; limited to 2.5–7.5 with `eleven_ttv_v4`.
- Other fields: `seed`, `stream_previews`, `should_enhance`, `quality`, `reference_audio_base64`
  (not with multilingual_ttv_v2), `prompt_strength` (0–1, default 0.6 on v4), remix session IDs.
  `output_format` is a query parameter (mp3/pcm/opus/ulaw/alaw; **no `wav_*` listed** here).
- Response: `previews[]` of `{audio_base_64, generated_voice_id, media_type, duration_secs,
  language}` plus `text`. 409 means "A generation for this preview is already in progress."
- Number of previews: "Voice Design creates 3 voice previews". [E5] The API reference itself does
  not state a count. Charge: "only… the number of credits to generate your preview text". [E6]
- Voice Design v4 (`eleven_ttv_v4`) "designs voices for Eleven v4". [E5]

**Create the voice `POST /v1/text-to-voice`** [E7]
- Required: `voice_name`, `voice_description`, `generated_voice_id`. Optional: `labels`,
  `played_not_selected_voice_ids`. It returns `voice_id` (category `generated`).

**Data** [E8]
- "By default, ElevenLabs retains data, in accordance with the Privacy Policy, to enhance services,
  troubleshoot issues, and ensure the security". Zero Retention Mode is Enterprise only, set per
  request with `enable_logging=false` on eligible endpoints. Whether default API inputs are used
  for model training: not found in the API docs (they point to the Privacy Policy).

## 3. HeyGen `POST /v3/videos`, `type: image`, engine `avatar_iv`

The adapter `internal/provider/heygen.go` sends: `type:image`, `image{type:asset_id}`,
`audio_asset_id`, `engine{type:avatar_iv}`, `resolution:1080p`, `aspect_ratio:9:16`, `title`,
and an `Idempotency-Key` header. Shot jobs add `expressiveness` (`high`, or `low` on a calmer
Regenerate) and the Step 10 `motion_prompt` (#190).

- **Motion settings** [H1][H2]
  - `expressiveness`: enum `high|medium|low`, "Photo avatars only. Defaults to 'low'… Avatar IV
    only; rejected when engine.type is 'avatar_v', 'heygen-avatar-6' or 'heygen-avatar-6-turbo'."
  - `motion_prompt`: string, "controlling avatar body motion and hand gestures"; supported for photo
    avatars and arbitrary images on Avatar IV.
  - The API has no "Stable"/"Expressive" names. The nearest API equivalent is `expressiveness`
    `low` (default) vs `high`. That this maps to the app's "Stable/Expressive" toggle is
    **not confirmed**.
  - Avatar 6 uses `engine.motion_expressiveness` `default|less` instead. [H1]
- **Resolution / aspect** [H1][H3]
  - `resolution`: `720p` (default) or `1080p`; `4k` only for Avatar III digital twins and studio
    avatars. 2K is Avatar 6 only (`engine.type` `heygen-avatar-6`, `resolution: 2k`).
  - `aspect_ratio`: `16:9` (default), `9:16`, `4:5`, `5:4`, `1:1`, `auto` (keeps the image's
    ratio). No `3:4`. The short edge is anchored to the resolution (1080p 4:5 → 1080×1350).
  - `output_format`: `mp4|webm`.
- **FPS**: not found in primary sources for `/v3/videos`.
- **Default engine change**: "Omitted, it is Avatar IV until January 1, 2027 and Avatar 6
  (heygen-avatar-6) from then… set {"type": "avatar_iv"} to keep Avatar IV." [H1][H4]
- `Idempotency-Key`: a repeat within 24 h replays the original response. [H1]
- **Data**: Zero Data Retention is Enterprise, with a 24 h–100 day retention window; "Enterprise
  data is excluded from AI training by default." Non-Enterprise retention and training terms:
  not found. [H5]

## 4. fal.ai (Wan)

**Endpoints that exist today** (fal public model list, `status: active`) [F1]
- Wan 2.2 image-to-video: `fal-ai/wan/v2.2-a14b/image-to-video` (also `/turbo`, `/lora`),
  `fal-ai/wan/v2.2-5b/image-to-video`.
- Wan 2.2 Animate: `fal-ai/wan/v2.2-14b/animate/move` and `fal-ai/wan/v2.2-14b/animate/replace`
  ("Wan-2.2 Animate Move/Replace"). Also `fal-ai/wan/v2.2-14b/speech-to-video`.
- Newer: `fal-ai/wan-25-preview/image-to-video`; `wan/v2.6/image-to-video` (and `/flash`);
  `fal-ai/wan/v2.7/image-to-video`, `/reference-to-video`, `/edit-video`;
  `alibaba/wan-3.0/image-to-video`, `alibaba/wan-3.0/reference-to-video`, `alibaba/wan-3.0-prime/*`.
  Deprecated: `fal-ai/wan-motion`, `fal-ai/wan-move`, `wan/v2.6/reference-to-video`.

**Wan 2.2 I2V A14B input** (official OpenAPI) [F2]
- Required `prompt`, `image_url`. `resolution` `480p|580p|720p` (default 720p); `aspect_ratio`
  `auto|16:9|9:16|1:1` (no 3:4). `num_frames` 17–161 (default 81); `frames_per_second` 4–60
  (default 16). Frame interpolation (`film` by default, 1 extra frame) multiplies the output fps
  when `adjust_fps_for_interpolation` is true (the default). Also `end_image_url`, `seed`,
  `negative_prompt`, `video_quality`, `enable_safety_checker`.
- Price: $0.08 per video second at 720p, $0.06 at 580p, $0.04 at 480p; "Video seconds are calculated
  at 16 frames per second." [F3] 161 frames ≈ 10 s of video.

**Wan 2.2 Animate move / replace** [F4][F5]
- Required `video_url` (driving video) and `image_url` (character). There is no `prompt` input and
  no duration or `num_frames`: the output follows the driving video. `resolution` `480p|580p|720p`
  (default **480p**). Also `guidance_scale` (default 1), `num_inference_steps` (default 20),
  `use_turbo`, `video_quality`, `seed`, `return_frames_zip`.
- Billing: frames ÷ 16 = billed video seconds, at the same per-second prices (example: 5 s at 60 fps,
  720p = $1.50).
- Max driving-video duration and output fps: not found in primary sources.

**Wan 3.0 I2V** (for comparison) [F6]: `start_image_url`, `duration` (default 5, null =
"smart"), `aspect_ratio` `adaptive|16:9|4:3|1:1|3:4|9:16`, `resolution` up to `1080p`, `audio` on
by default; $0.05/$0.10/$0.20 per second at 480p/720p/1080p.

**Queue API** [F7]
- Submit `POST https://queue.fal.run/{endpoint_id}`, which returns `request_id`, `status_url`,
  `response_url` and `cancel_url`. Status `GET …/requests/{id}/status?logs=1` returns `IN_QUEUE`,
  `IN_PROGRESS` or `COMPLETED`. Result `GET …/requests/{id}`. Cancel `PUT …/requests/{id}/cancel`:
  a request still `IN_QUEUE` "is removed immediately and is never processed"; one `IN_PROGRESS` "may
  still complete".
- Auth header `Authorization: Key $FAL_KEY`. [F4]
- fal retries failed runners automatically on the queue. `X-Fal-No-Retry` turns retries off, and
  `X-Fal-Request-Start-Timeout` caps the wait. [F8][F9] A client idempotency key: not found.
- Inputs are URLs (fal CDN upload or any public or presigned URL; URLs that need auth headers fail)
  or base64 data URIs (not recommended above a few KB). [F10]

**Data** [F11]
- Request payloads (inputs and outputs) are stored for **90 days** by default; `X-Fal-Store-IO: 0`
  turns this off per request. CDN files are retained separately; `X-Fal-Object-Lifecycle-Preference`
  (`expiration_duration_seconds`) or an account default sets their expiry. "ZDR is not enabled by
  default." The default CDN expiry when nothing is set: not found. Training use of inputs: not found.

## 5. Anthropic API (script planning and vision QC)

- Current models: `claude-fable-5-2`, `claude-opus-5-5`, `claude-sonnet-5-5`, `claude-haiku-5-5`.
  All have a 1M-token context and 128K max output. Prices per MTok input/output: $8/$40,
  $4/$20, $2/$10, and Haiku from $0.10/$0.50. [A1]
- Structured JSON output: `output_config.format` with `type: "json_schema"`; the supported list
  includes all four models above. [A2]
- Images: base64, URL or Files API `file_id`. Up to 600 images per request (100 for models with a
  200k context). Max 8000×8000 px; a stricter per-image limit applies above 20 images. 10 MB per
  image (base64) on the Claude API. Request size limit 128 MB. [A3]
- Claude 4.7 and later downscale to a long edge of 2,576 px (≤4,784 visual tokens). [A3]
- "Retained data is never used for model training without your express permission"; prompts and
  outputs are not retained by default except for Covered Models. [A4]

## Open questions / not confirmed

1. OpenAI: does `/v1/images/*` accept an idempotency key? Not found. Treat a timeout as ambiguous.
2. OpenAI: current per-token rates for `gpt-image-2` (the pricing page lists only 2.6); exact
   multipart field name for several edit images.
3. OpenAI: whether `gpt-image-2.6-*` matches `gpt-image-2` on face and product consistency (a
   product test, not an API fact). Migration is forced by Feb 10, 2027.
4. ElevenLabs: `voice_description` length limits; whether `language_code` applies to
   `flash_v2_5`; whether default API inputs are used for training (Privacy Policy, not read).
5. HeyGen: output fps; whether the app's "Stable/Expressive" maps to `expressiveness`
   `low/high`; retention for non-Enterprise accounts.
6. fal: idempotency; max driving-video length and output fps for Animate; default CDN expiry;
   training use; no per-request cost in the response (the queue result schema has none).
7. Wan 2.2 I2V has no 3:4 enum. Does `aspect_ratio: auto` on a 3:4 image keep 3:4 at 720p?
   Needs one live test.

## Implications for the spec

- **3:4 at 2K and 9:16 at 2K images**: reachable with `gpt-image-2` custom sizes `1536x2048` and
  `1152x2048`, but only until Feb 10, 2027. Spec the image adapter against
  `gpt-image-2.6-sunburst`/`-flare`, which share the size rules, and pin the model ID per Take.
- **Medium quality**: reachable (`quality: medium`) on all GPT Image models.
- **4 outputs**: reachable in one call (`n: 4`, max 10). The cost is 4× the output tokens, and one
  request is one paid unit for reconciliation.
- **Reference pack**: up to 16 reference images per edit; `input_fidelity` must be omitted.
- **Actual cost**: OpenAI returns `usage` tokens (cost = tokens × rate card); ElevenLabs returns
  `character-cost`; HeyGen and fal return none, so their cost stays an estimate (duration × rate,
  fal at frames ÷ 16).
- **Retries**: only HeyGen has an idempotency key. OpenAI, ElevenLabs and fal ambiguous failures
  need reconciliation, never a blind retry.
- **An uncertain fal submit is not cancelled.** Cancelling needs the `request_id`, and an uncertain
  submit is exactly the one whose answer, with that ID, never arrived. The job stays
  `needs_reconciliation`; an operator looks for the request in the fal dashboard and settles it with
  `provider-check resolve --op ID` and `--external-id X` or `--failed [--cost-usd N]`. It is never
  sent again.
- **fal inputs need a public Storage.** fal fetches the presigned URLs from its own servers, so
  `S3_ENDPOINT` must be reachable from the internet. A MinIO on `127.0.0.1` passes the local tests
  but fal cannot read from it, and Storage in a directory presigns nothing.
- **Voice**: Indonesian TTS is reachable on `eleven_v4`/`eleven_v3` with `language_code: id`, WAV
  output (44.1 kHz needs Pro). Voice Design returns 3 previews; the chosen `generated_voice_id`
  becomes a pinned `voice_id` through `POST /v1/text-to-voice`.
- **Expressive mode**: reachable as `expressiveness: high` (plus optional `motion_prompt`) on
  Avatar IV only; the adapter must send it, as it does not today. Keep `engine: avatar_iv`
  explicit before 2027-01-01, or move to Avatar 6 (`motion_expressiveness`, 2K).
- **HeyGen 3:4 is not available** (`4:5` or `auto` are the nearest).
- **Wan 2.2**: both SOP endpoints exist (`fal-ai/wan/v2.2-a14b/image-to-video`,
  `fal-ai/wan/v2.2-14b/animate/move|replace`), but **max 720p** and Animate defaults to 480p.
  2K video needs another model; Wan 3.0 reaches 1080p and 3:4.
- **Data**: set `X-Fal-Store-IO: 0` and a CDN lifecycle on fal calls that carry Client assets; OpenAI
  keeps abuse logs for 30 days; ZDR at every vendor is Enterprise or by agreement.

## Citations

- O1. https://developers.openai.com/api/docs/deprecations
- O2. https://developers.openai.com/api/docs/models/gpt-image-2
- O3. https://developers.openai.com/api/reference/resources/images/methods/edit
- O4. https://developers.openai.com/api/reference/resources/images/methods/generate
- O5. https://developers.openai.com/api/docs/guides/image-generation
- O6. https://developers.openai.com/api/reference/overview
- O7. https://developers.openai.com/api/docs/pricing
- O8. https://developers.openai.com/api/docs/guides/your-data
- E1. https://elevenlabs.io/docs/api-reference/text-to-speech/convert
- E2. https://elevenlabs.io/docs/overview/models
- E3. https://elevenlabs.io/docs/api-reference/introduction
- E4. https://elevenlabs.io/docs/api-reference/text-to-voice/design
- E5. https://elevenlabs.io/docs/overview/capabilities/voices
- E6. https://elevenlabs.io/docs/eleven-creative/voices/voice-design
- E7. https://elevenlabs.io/docs/api-reference/text-to-voice/create
- E8. https://elevenlabs.io/docs/eleven-api/resources/zero-retention-mode
- H1. https://developers.heygen.com/docs/reference/create-video (OpenAPI in the `.md` variant)
- H2. https://developers.heygen.com/docs/avatar-iv
- H3. https://developers.heygen.com/docs/image-to-video
- H4. https://developers.heygen.com/docs/changelog
- H5. https://developers.heygen.com/docs/compliance
- F1. https://api.fal.ai/v1/models?q=wan (fal Platform API model search, unauthenticated)
- F2. https://fal.ai/api/openapi/queue/openapi.json?endpoint_id=fal-ai/wan/v2.2-a14b/image-to-video
- F3. https://fal.ai/models/fal-ai/wan/v2.2-a14b/image-to-video/llms.txt
- F4. https://fal.ai/models/fal-ai/wan/v2.2-14b/animate/move/llms.txt
- F5. https://fal.ai/api/openapi/queue/openapi.json?endpoint_id=fal-ai/wan/v2.2-14b/animate/replace
- F6. https://fal.ai/models/alibaba/wan-3.0/image-to-video/llms.txt
- F7. https://fal.ai/docs/documentation/model-apis/inference/queue
- F8. https://fal.ai/docs/documentation/model-apis/inference/reliability
- F9. https://fal.ai/docs/model-apis/model-endpoints/queue
- F10. https://fal.ai/docs/documentation/model-apis/fal-cdn
- F11. https://fal.ai/docs/documentation/model-apis/media-expiration
- A1. https://platform.claude.com/docs/en/models/overview
- A2. https://platform.claude.com/docs/en/build-with-claude/structured-outputs
- A3. https://platform.claude.com/docs/en/build-with-claude/vision
- A4. https://platform.claude.com/docs/en/manage-claude/api-and-data-retention
