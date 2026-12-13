# Provider APIs: HeyGen and ElevenLabs

Research notes behind `internal/provider` (researched 2026-12-13 from the vendors' public docs). Items marked **UNVERIFIED** were not confirmed by the docs; check them on the first live run and update this file.

## HeyGen

**Auth and errors**
- Base URL `https://api.heygen.com`, header `x-api-key: <key>` (`Authorization: Bearer` is OAuth only).
- Errors: `{"error":{"code","message","param","doc_url"}}`. A 429 carries `Retry-After` in seconds. Every response has `X-HeyGen-Request-Id`.

**Asset upload: `POST /v3/assets`**
- `multipart/form-data` with one field, `file`; the type is sniffed from the bytes.
- png/jpeg up to 32 MB; mp3/wav/m4a up to 50 MB. Larger files use the presigned S3 flow (200 MB).
- Response `{"data":{"asset_id","url","mime_type","size_bytes"}}`. Asset IDs do not expire. `Idempotency-Key` is accepted here too.

**Create video, Avatar IV: `POST /v3/videos`** (the route the adapter uses)
- Body: `{"type":"image","image":{"type":"asset_id","asset_id":"…"},"audio_asset_id":"…","engine":{"type":"avatar_iv"},"resolution":"1080p","aspect_ratio":"9:16","title":"…","callback_url":"…","callback_id":"…"}`.
- `image` may also be `{"type":"url",…}` or `{"type":"base64",…}`; `audio_url` may replace `audio_asset_id`. Either audio field excludes `script` and `voice_id`, so no HeyGen voice is used (ADR 0009).
- `resolution`: `720p` (default) or `1080p`. `aspect_ratio`: `16:9` (default), `9:16`, `1:1`, `4:5`, `5:4`, `auto`. Optional `motion_prompt`, `expressiveness` (`low`/`medium`/`high`).
- **The default engine changes from Avatar IV to Avatar 6 on 2027-01-01.** Always send `engine` explicitly.
- `Idempotency-Key`: 1–255 chars of `[A-Za-z0-9_:.-]`. A repeat within 24 h replays the original response; a repeat while the first is running returns 409 `request_in_progress`. **UNVERIFIED:** whether a repeat with a different body (e.g. new asset IDs after a re-upload) replays or is rejected.
- Response `{"data":{"video_id","status","resolution","resolution_note"}}`. The reference example shows status `waiting`, which is not in the documented status list. A photo with no detectable face returns 400.

**Create video, Avatar 6: `POST /v3/models/avatars`** (not used yet)
- Body: `{"model":"heygen-avatar-6"|"heygen-avatar-6-turbo","reference_images":[{"type":"asset_id","asset_id":…}],"audio":{"type":"asset_id"|"url",…},"resolution":"1080p"|"2k","callback_url","callback_id"}`; optional `motion_prompt`, `motion_expressiveness`, `output_width`/`output_height`.
- No `aspect_ratio`: output follows the image shape. Returns `202 {"data":{"video_id","status":"pending"}}`; poll `GET /v3/models/videos/{id}`.
- **UNVERIFIED:** whether this endpoint accepts `Idempotency-Key`.

**Status: `GET /v3/videos/{video_id}`**
- `status`: `pending`, `processing`, `completed`, `failed` (Avatar 6 adds `cancelled`).
- `data` fields: `id`, `title`, `status`, `created_at`, `completed_at`, `video_url` (signed and expiring; poll again for a fresh link), `thumbnail_url`, `subtitle_url`, `duration` in seconds, `failure_code`, `failure_message`. Avatar 6 adds `width`, `height`, `aspect_ratio` and failure codes `generation_failed`, `generation_cancelled`, `moderation_rejected`.
- No cost or credits in any response.

**Pricing**
- No public per-second USD price; self-serve prices show only after sign-in at platform.heygen.com/pricing.
- The burst-pricing page gives "Avatar IV: 0.1 credits/sec" as an Enterprise example; with 1 API credit = US$1 that is US$0.10/s. **UNVERIFIED** for self-serve. `HEYGEN_USD_PER_SECOND` in `.env` defaults to 0.10.
- `POST /v3/pricing/estimate` prices Avatar 6 jobs in advance, not `/v3/videos`.

**Webhooks** (M2 worker)
- Register with `POST /v3/webhooks/endpoints` or pass `callback_url` per job. Events `avatar_video.success`, `avatar_video.fail`; payload `{"event_type","event_data":{"video_id","url","callback_id"}}`.
- At-least-once delivery. Deduplicate on `x-heygen-event-id` (same for every attempt of an event); `x-heygen-delivery-id` is per delivery.
- Registered endpoints get a `signature` header (hex HMAC-SHA256 of the raw body). `callback_url` deliveries are **not signed**: fetch the job from the API before acting.
- Answer 2xx within 5 s. Retries stop after about 35 s; recover missed events with `GET /v3/webhooks/events`.

Sources: developers.heygen.com/docs/image-to-video.md, /docs/avatar-iv.md, /docs/models/avatar-6.md, /docs/reference/create-video.md, /docs/reference/get-video.md, /docs/reference/upload-asset.md, /docs/upload-assets.md, /docs/webhooks.md, /docs/webhook-retries.md, /docs/webhook-events.md, /docs/pricing-estimate.md, /docs/burst.md

## ElevenLabs

**Text to speech: `POST https://api.elevenlabs.io/v1/text-to-speech/{voice_id}`**
- Headers `xi-api-key`, `Content-Type: application/json`. The response body is raw audio.
- Query `output_format` (default `mp3_44100_128`): `mp3_{22050_32, 24000_48, 44100_32/64/96/128/192}`, `pcm_{8000…48000}`, `wav_{8000,16000,22050,24000,32000,44100,48000}`, `opus_48000_*`, `ulaw_8000`, `alaw_8000`. mp3 192 kbps needs Creator+; pcm/wav at 44.1 kHz need Pro+. The adapter uses `wav_24000` so duration is exact.
- Query `enable_logging` (default true); false means zero retention and no history, Enterprise only.
- Body: `text` (required), `model_id` (default `eleven_multilingual_v2`), `language_code`, `voice_settings` {`stability`, `similarity_boost`, `style`, `use_speaker_boost`, `speed`}, `seed` (best effort), `previous_text`, `next_text`, `previous_request_ids`/`next_request_ids` (up to 3), `pronunciation_dictionary_locators`, `apply_text_normalization` (`auto`/`on`/`off`).

**Indonesian (`id`)**
- Supported by `eleven_v4`, `eleven_v4_turbo`, `eleven_v3`, `eleven_v3_conversational`, `eleven_multilingual_v2`, `eleven_flash_v2_5`.
- `language_code` is documented for v4, v4 Turbo, v3 and v3 Conversational, and explicitly **not** for `multilingual_v2`; **UNVERIFIED** for `flash_v2_5`. Unsupported codes are ignored, not rejected.
- Characters per request: v3 5,000; multilingual_v2 10,000; flash_v2_5 40,000; v4 100,000.

**Accounting headers**
- `request-id`, `character-cost` (not `x-character-count`) and `x-trace-id`. A `history-item-id` header is **UNVERIFIED**.

**Idempotency and reconciliation**
- No idempotency key for TTS, so an ambiguous send needs manual reconciliation.
- `GET /v1/history`: `page_size` (max 1000), `start_after_history_item_id`, `voice_id`, `model_id` (requires `source`), `date_after_unix`, `date_before_unix`, `sort_direction`, `source` (`TTS`), `search`. Returns `{history[], has_more, last_history_item_id}`; items carry `history_item_id`, `request_id`, `date_unix`, `character_count_change_from`/`_to`, `text`, `voice_id`, `model_id`, `output_format`.
- There is no lookup by request ID: filter by time window and voice, then match `request_id` or `text`. `GET /v1/history/{history_item_id}` returns one item; `/audio` and `/download` sub-resources exist.

**Pricing**
- Per character. List prices per 1K characters: v4, v3, Multilingual v2 US$0.08; v4 Turbo, v3 Conversational, Flash/Turbo US$0.04 (elevenlabs.io/pricing/api, a marketing page, not the docs).

Sources: elevenlabs.io/docs/api-reference/text-to-speech/convert.md, /docs/overview/models.md, /docs/api-reference/history/list.md, /docs/api-reference/history/get.md, /docs/api-reference/introduction.md, elevenlabs.io/pricing/api
