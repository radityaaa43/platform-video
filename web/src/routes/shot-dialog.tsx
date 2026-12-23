import { useCallback, useEffect, useRef, useState } from "react";
import { useFetcher } from "react-router";

import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Checkbox } from "@/design-system/ui/checkbox";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/design-system/ui/select";
import { toast } from "@/design-system/ui/sonner";
import { Textarea } from "@/design-system/ui/textarea";
import { UnsavedWork, useKept, type UnsavedWorkRef } from "@/lib/unsaved-work";
import { termHint } from "@/messages";
import { audioLabels, framingLabels, productStateLabels, roleLabels, routeLabels, staleShotMessage, type Shot, type ShotField, type ShotResult, type StoryboardOptions } from "@/routes/storyboard-form";

type Item = { value: string; label: string };

/** A Select that posts its choice under `name`; `value` "" means none. */
function Choice({ id, name, label, items, value, onChange, placeholder, invalid, describedBy }: { id: string; name: string; label: string; items: Item[]; value: string; onChange: (v: string) => void; placeholder?: string; invalid?: boolean; describedBy?: string }) {
  return (
    <>
      <input type="hidden" name={name} value={value} />
      <Select items={items} value={value} onValueChange={(v) => onChange(v ?? "")}>
        <SelectTrigger id={id} aria-label={label} className="w-full max-md:h-11" aria-invalid={invalid || undefined} aria-describedby={describedBy}>
          <SelectValue placeholder={placeholder} />
        </SelectTrigger>
        <SelectContent>
          <SelectGroup>
            {items.map((item) => (
              <SelectItem key={item.value} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectGroup>
        </SelectContent>
      </Select>
    </>
  );
}

type FormProps = { shot: Shot; versionId: number; options: StoryboardOptions };

/** A button that opens the form for one Shot's specification; it posts to the current route's action. */
export function ShotDialog({ trigger, shot: current, shots, ...form }: FormProps & { shots: Shot[]; trigger: React.ReactElement }) {
  // After a session that ended with this form open, the form opens again with what was typed.
  const [open, setOpen] = useState(useKept(`shot:${current.id}`) !== null);
  const unsaved = useRef<UnsavedWorkRef>(null);
  // The form stays on the Shot it opened with: the page reloads behind it, and a save must still name the version the person saw.
  const [{ shot, reloaded }, setBase] = useState({ shot: current, reloaded: false });
  // After a reload the Shot may sit at another position, or a fork may have taken its place.
  const latest = shots.find((s) => s.id === shot.id || s.parentShotId === shot.id) ?? current;
  const onDone = useCallback((forked: boolean) => {
    setOpen(false);
    toast(forked ? "Shot sudah dipakai versi yang terkunci, jadi perubahan Anda disimpan sebagai fork." : "Shot tersimpan.");
  }, []);
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next && unsaved.current) return unsaved.current.leave(() => setOpen(false));
        if (next) setBase({ shot: current, reloaded: false });
        setOpen(next);
      }}
    >
      <DialogTrigger render={trigger} />
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Ubah Shot {roleLabels[shot.role]}</DialogTitle>
          <DialogDescription>
            {shot.usedBy > 1
              ? `Shot ini dibagikan ke ${shot.usedBy} Variant. Perubahan berlaku untuk semuanya.`
              : "Shot ini milik Variant ini saja. Isi spesifikasinya selengkap mungkin sebelum dikunci."}{" "}
            Jika Shot ini sudah dipakai Storyboard Version yang terkunci, perubahan membuat fork: Shot baru yang menggantikannya di versi ini saja.
          </DialogDescription>
        </DialogHeader>
        <ShotForm key={`${shot.id}-${shot.version}-${reloaded}`} {...form} shot={shot} unsaved={unsaved} autoFocus={reloaded} onDone={onDone} onLoadLatest={() => setBase({ shot: latest, reloaded: true })} />
      </DialogContent>
    </Dialog>
  );
}

/** `autoFocus` keeps the keyboard in the form when "Muat versi terbaru", the button just pressed, goes away with the old one. */
function ShotForm({ shot, versionId, options, unsaved, autoFocus, onDone, onLoadLatest }: FormProps & { unsaved: React.Ref<UnsavedWorkRef>; autoFocus: boolean; onDone: (forked: boolean) => void; onLoadLatest: () => void }) {
  const fetcher = useFetcher<ShotResult>();
  const errors = fetcher.data && "errors" in fetcher.data ? fetcher.data.errors : {};
  const stale = fetcher.data && "stale" in fetcher.data;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data ? fetcher.data : undefined;
  useEffect(() => {
    if (done) onDone(done.forked);
  }, [done, onDone]);

  const item = `shot:${shot.id}`;
  const kept = useKept(item);
  const was = kept?.values;
  const [framing, setFraming] = useState<string>(was?.get("framing") ?? shot.framing);
  const [audio, setAudio] = useState<string>(was?.get("audioMode") ?? shot.audioMode);
  const [route, setRoute] = useState<string>(was?.get("productionRoute") ?? (shot.routeChosen ? shot.productionRoute : ""));
  const [sku, setSku] = useState(was?.get("skuId") ?? (shot.sku ? String(shot.sku.id) : ""));
  const [asset, setAsset] = useState(was?.get("skuAssetId") ?? (shot.skuAsset ? String(shot.skuAsset.id) : ""));
  const [scene, setScene] = useState(was?.get("sceneVersionId") ?? (shot.scene ? String(shot.scene.versionId) : ""));
  const [productState, setProductState] = useState<string>(was?.get("productState") ?? shot.productState ?? "");
  const [sources, setSources] = useState(new Set(was ? was.getAll("sourceAssetId").map(Number) : shot.sourceAssets.map((a) => a.id)));
  const [claims, setClaims] = useState(new Set(was ? was.getAll("claimId").map(Number) : shot.claims.map((c) => c.id)));

  const none = { value: "", label: "Belum dipilih" };
  const files = options.skus.find((k) => String(k.id) === sku)?.assets ?? [];
  const assetLabel = (a: { version: number; kind: string; filename?: string }) => `Versi ${a.version}, ${a.kind === "video" ? "video" : "gambar"}${a.filename ? `, ${a.filename}` : ""}`;
  const bad = (f: ShotField) => (errors[f] ? ({ invalid: true, describedBy: `shot-${f}-error` } as const) : {});
  const message = (f: ShotField) => (errors[f] ? <FieldError id={`shot-${f}-error`}>{errors[f]}</FieldError> : null);
  const ariaBad = (f: ShotField) => (errors[f] ? ({ "aria-invalid": true, "aria-describedby": `shot-${f}-error` } as const) : {});

  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      <input type="hidden" name="intent" value="update" />
      <input type="hidden" name="versionId" value={versionId} />
      <input type="hidden" name="shotId" value={shot.id} />
      {/* Restored values were typed over the version the person saw then, so the server still notices a newer one. */}
      <input type="hidden" name="baseVersion" value={was?.get("baseVersion") ?? shot.version} />
      <UnsavedWork ref={unsaved} item={item} kept={kept} saved={fetcher.data && "ok" in fetcher.data} />
      {errors.form ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{errors.form}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        <div className="grid gap-6 sm:grid-cols-2">
          <Field data-invalid={errors.durationSeconds ? true : undefined}>
            <FieldLabel htmlFor="shot-duration">Durasi target (detik)</FieldLabel>
            <Input id="shot-duration" name="durationSeconds" type="number" inputMode="numeric" min={1} max={60} defaultValue={was?.get("durationSeconds") ?? shot.durationSeconds} autoFocus={autoFocus} className="max-md:h-11" {...ariaBad("durationSeconds")} />
            {message("durationSeconds")}
          </Field>
          <Field>
            <FieldLabel htmlFor="shot-framing">Framing</FieldLabel>
            <Choice id="shot-framing" name="framing" label="Framing" items={Object.entries(framingLabels).map(([value, label]) => ({ value, label }))} value={framing} onChange={setFraming} />
          </Field>
        </div>
        <Field data-invalid={errors.action ? true : undefined}>
          <FieldLabel htmlFor="shot-action">Aksi</FieldLabel>
          <Textarea id="shot-action" name="action" defaultValue={was?.get("action") ?? shot.action} maxLength={1000} {...ariaBad("action")} />
          <FieldDescription>Apa yang terlihat di layar. Saran cara produksi dihitung dari risiko aksi ini.</FieldDescription>
          {message("action")}
        </Field>
        <Field data-invalid={errors.dialogue ? true : undefined}>
          <FieldLabel htmlFor="shot-dialogue">Dialog atau voice-over</FieldLabel>
          <Textarea id="shot-dialogue" name="dialogue" defaultValue={was?.get("dialogue") ?? shot.dialogue} maxLength={1000} {...ariaBad("dialogue")} />
          {message("dialogue")}
        </Field>
        <div className="grid gap-6 sm:grid-cols-2">
          <Field>
            <FieldLabel htmlFor="shot-audio">Mode audio</FieldLabel>
            <Choice id="shot-audio" name="audioMode" label="Mode audio" items={Object.entries(audioLabels).map(([value, label]) => ({ value, label }))} value={audio} onChange={setAudio} />
          </Field>
          <Field>
            <FieldLabel htmlFor="shot-route">Cara produksi</FieldLabel>
            <Choice
              id="shot-route"
              name="productionRoute"
              label="Cara produksi"
              items={[{ value: "", label: `Ikuti saran (${routeLabels[shot.suggestedRoute]})` }, ...Object.entries(routeLabels).map(([value, label]) => ({ value, label }))]}
              value={route}
              onChange={setRoute}
            />
          </Field>
        </div>
        <Field data-invalid={errors.skuId ? true : undefined}>
          <FieldLabel htmlFor="shot-sku">SKU</FieldLabel>
          <Choice
            id="shot-sku"
            name="skuId"
            label="SKU"
            items={[none, ...options.skus.map((k) => ({ value: String(k.id), label: `${k.productName} / ${k.name}` }))]}
            value={sku}
            onChange={(v) => {
              setSku(v);
              setAsset("");
              setSources(new Set());
            }}
            {...bad("skuId")}
          />
          {message("skuId")}
        </Field>
        <Field data-invalid={errors.skuAssetId ? true : undefined}>
          <FieldLabel htmlFor="shot-asset">Versi aset SKU</FieldLabel>
          <Choice id="shot-asset" name="skuAssetId" label="Versi aset SKU" items={[none, ...files.map((a) => ({ value: String(a.id), label: assetLabel(a) }))]} value={asset} onChange={setAsset} {...bad("skuAssetId")} />
          <FieldDescription>{sku === "" ? "Pilih SKU lebih dulu." : files.length === 0 ? "SKU ini belum punya berkas di Reference Pack." : "Versi Reference Pack yang dikunci untuk Shot ini."}</FieldDescription>
          {message("skuAssetId")}
        </Field>
        <Field data-invalid={errors.productState ? true : undefined}>
          <FieldLabel htmlFor="shot-product-state">Product State</FieldLabel>
          <Choice id="shot-product-state" name="productState" label="Product State" items={Object.entries(productStateLabels).map(([value, label]) => ({ value, label }))} value={productState} onChange={setProductState} {...bad("productState")} />
          <FieldDescription>Kondisi SKU di Shot ini. Gambar awal Shot menampilkan produk dalam kondisi ini.</FieldDescription>
          {message("productState")}
        </Field>
        <FieldSet data-invalid={errors.sourceAssetIds ? true : undefined}>
          <FieldLegend variant="label">Aset sumber</FieldLegend>
          {files.length === 0 ? <FieldDescription>Belum ada berkas yang bisa dipilih.</FieldDescription> : null}
          {files.map((a) => (
            <Field key={a.id} orientation="horizontal">
              <Checkbox
                id={`shot-source-${a.id}`}
                name="sourceAssetId"
                value={String(a.id)}
                checked={sources.has(a.id)}
                onCheckedChange={(on) => setSources((s) => new Set(on ? [...s, a.id] : [...s].filter((x) => x !== a.id)))}
              />
              <FieldLabel htmlFor={`shot-source-${a.id}`} className="font-normal">
                {assetLabel(a)}
              </FieldLabel>
            </Field>
          ))}
          {message("sourceAssetIds")}
        </FieldSet>
        <FieldSet data-invalid={errors.claimIds ? true : undefined}>
          <FieldLegend variant="label">Klaim disetujui yang dikutip</FieldLegend>
          <FieldDescription>Centang klaim yang diucapkan di Shot ini. Saat versi dikunci, setiap klaim harus masih berlaku untuk SKU Shot.</FieldDescription>
          {options.claims.length === 0 ? <FieldDescription>Brand ini belum punya klaim yang disetujui.</FieldDescription> : null}
          {options.claims.map((c) => (
            <Field key={c.id} orientation="horizontal">
              <Checkbox
                id={`shot-claim-${c.id}`}
                name="claimId"
                value={String(c.id)}
                checked={claims.has(c.id)}
                onCheckedChange={(on) => setClaims((s) => new Set(on ? [...s, c.id] : [...s].filter((x) => x !== c.id)))}
              />
              <FieldLabel htmlFor={`shot-claim-${c.id}`} className="font-normal">
                {c.text}
              </FieldLabel>
            </Field>
          ))}
          {message("claimIds")}
        </FieldSet>
        <Field data-invalid={errors.sceneVersionId ? true : undefined}>
          <FieldLabel htmlFor="shot-scene">Versi Scene</FieldLabel>
          <Choice
            id="shot-scene"
            name="sceneVersionId"
            label="Versi Scene"
            items={[none, ...options.scenes.flatMap((s) => s.versions.map((v) => ({ value: String(v.versionId), label: `${s.name}, versi ${v.version}` })))]}
            value={scene}
            onChange={setScene}
            {...bad("sceneVersionId")}
          />
          <FieldDescription>{termHint.scene}</FieldDescription>
          {message("sceneVersionId")}
        </Field>
      </FieldGroup>
      {/* Beside the button just pressed: the top of this long form is out of view. */}
      {stale ? (
        <Alert variant="destructive" role="alert">
          <AlertTitle>{staleShotMessage}</AlertTitle>
          <AlertDescription>Isian Anda masih ada di sini. Salin bagian yang Anda perlukan, karena versi terbaru akan menggantikannya.</AlertDescription>
          <Button type="button" variant="outline" size="sm" className="mt-2 w-fit max-md:h-11" loading={fetcher.state !== "idle"} onClick={onLoadLatest}>
            Muat versi terbaru
          </Button>
        </Alert>
      ) : null}
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
        <Button type="submit" loading={fetcher.state !== "idle"} className="max-md:h-11">
          Simpan Shot
        </Button>
      </div>
    </fetcher.Form>
  );
}
