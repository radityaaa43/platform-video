import { useId, useState } from "react";
import { ChevronRightIcon, MoreHorizontalIcon, PackageIcon, PlusIcon } from "lucide-react";
import { toast } from "sonner";

import { BrandNav } from "@/design-system/components/brand-nav";
import { Breadcrumbs } from "@/design-system/components/breadcrumbs";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { DurationField } from "@/design-system/components/duration-field";
import { DurationTimeline } from "@/design-system/components/duration-timeline";
import { EmptyState } from "@/design-system/components/empty-state";
import { FoldedGroup } from "@/design-system/components/folded-group";
import { ConfirmDialog } from "@/design-system/components/confirm-dialog";
import { CostLabel } from "@/design-system/components/cost-label";
import { EntityCard, EntityGrid } from "@/design-system/components/entity-card";
import { MediaGrid, MediaTile } from "@/design-system/components/media-tile";
import { PurgedMedia } from "@/design-system/components/purged-media";
import { TypedConfirmDialog } from "@/design-system/components/typed-confirm-dialog";
import { Monogram, monogramTiles } from "@/design-system/components/monogram";
import { PageHeader } from "@/design-system/components/page-header";
import { GateChecklist } from "@/design-system/components/gate-checklist";
import { NotificationBell } from "@/design-system/components/notification-bell";
import { ChoiceCardGroup } from "@/design-system/components/choice-card-group";
import { Stepper } from "@/design-system/components/stepper";
import { ReorderRow } from "@/design-system/components/reorder-row";
import { AspectList } from "@/design-system/components/aspect-list";
import { ReviewActions, ReviewPane } from "@/design-system/components/review-pane";
import { SelectableList } from "@/design-system/components/selectable-list";
import { Section } from "@/design-system/components/section";
import { StageStrip } from "@/design-system/components/stage-strip";
import { StatGrid, StatTile } from "@/design-system/components/stat-tile";
import { NavigationProgress } from "@/design-system/components/navigation-progress";
import { AppShellSkeleton } from "@/design-system/components/app-shell-skeleton";
import { PublicationStatusBadge } from "@/design-system/components/publication-status-badge";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Thumbnail } from "@/design-system/components/thumbnail";
import { StudioMark } from "@/design-system/components/studio-mark";
import { ThemeToggle } from "@/design-system/components/theme-toggle";
import { VideoCard, VideoCardGrid } from "@/design-system/components/video-card";
import { VideoPlayer } from "@/design-system/components/video-player";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { AspectRatio } from "@/design-system/ui/aspect-ratio";
import { Avatar, AvatarFallback } from "@/design-system/ui/avatar";
import { Badge } from "@/design-system/ui/badge";
import { Breadcrumb, BreadcrumbEllipsis, BreadcrumbItem, BreadcrumbLink, BreadcrumbList, BreadcrumbPage, BreadcrumbSeparator } from "@/design-system/ui/breadcrumb";
import { Button } from "@/design-system/ui/button";
import { Checkbox } from "@/design-system/ui/checkbox";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/design-system/ui/card";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger } from "@/design-system/ui/dropdown-menu";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/design-system/ui/empty";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { Label } from "@/design-system/ui/label";
import { Pagination, PaginationContent, PaginationItem, PaginationLink, PaginationNext, PaginationPrevious } from "@/design-system/ui/pagination";
import { Popover, PopoverContent, PopoverDescription, PopoverHeader, PopoverTitle, PopoverTrigger } from "@/design-system/ui/popover";
import { Progress } from "@/design-system/ui/progress";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/design-system/ui/select";
import { Separator } from "@/design-system/ui/separator";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from "@/design-system/ui/sheet";
import { Skeleton } from "@/design-system/ui/skeleton";
import { Switch } from "@/design-system/ui/switch";
import { Spinner } from "@/design-system/ui/spinner";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/design-system/ui/table";
import { Textarea } from "@/design-system/ui/textarea";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/design-system/ui/collapsible";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/design-system/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@/design-system/ui/toggle-group";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/design-system/ui/tooltip";
import { publicationStatus, type PublicationStatus } from "@/lib/publication-status";

// A 9:16 grey frame stands in for a poster, and an empty source for a video: the showcase needs no media file.
const SAMPLE_POSTER = "data:image/svg+xml;utf8," + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="90" height="160"><rect width="90" height="160" fill="#8b8b8b"/></svg>');
const SAMPLE_VIDEO = "data:video/mp4;base64,";

const buttonVariants = ["default", "outline", "secondary", "ghost", "destructive", "link"] as const;
const buttonSizes = ["xs", "sm", "default", "lg"] as const;
const badgeVariants = ["default", "secondary", "success", "warning", "destructive", "outline"] as const;
const tones = ["info", "waiting", "pass", "fail", "neutral"] as const;
const publicationStatuses = Object.keys(publicationStatus) as PublicationStatus[];
const roles = [
  { value: "brand_editor", label: "Brand Editor" },
  { value: "qc_reviewer", label: "QC Reviewer" },
  { value: "client_viewer", label: "Client Viewer" },
];

/**
 * Every component in one theme. The wrapper class scopes the tokens, so both themes show side by side
 * whatever the page theme is; overlays (dialog, sheet, menus) open in the page theme.
 */
/** A TypedConfirmDialog behind a button; the name to type is "Contoh 1". */
function ShowcaseTypedConfirm() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button variant="destructive" onClick={() => setOpen(true)}>
        Hapus contoh
      </Button>
      <TypedConfirmDialog open={open} onOpenChange={setOpen} title="Hapus Contoh 1?" description="Contoh ini dihapus dan tidak bisa dikembalikan." name="Contoh 1" confirmLabel="Hapus" onConfirm={() => setOpen(false)}>
        <p className="text-meta text-muted-foreground">Yang terdampak: 1 contoh.</p>
      </TypedConfirmDialog>
    </>
  );
}

function ShowcaseConfirm() {
  const [open, setOpen] = useState(false);
  return (
    <div>
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        trigger={<Button>Kunci contoh</Button>}
        title="Kunci Contoh 1?"
        description="Setelah dikunci, contoh ini tidak bisa diubah lagi."
        confirmLabel="Kunci contoh"
        onConfirm={() => toast("Contoh terkunci.")}
      />
    </div>
  );
}

function ThemePanel({ theme, label }: { theme: "light" | "dark"; label: string }) {
  const uid = useId();
  const [picked, setPicked] = useState(1);
  const [aspectJudgement, setAspectJudgement] = useState<Partial<Record<"audio" | "cta" | "claims", "PASS" | "FAIL">>>({ audio: "PASS", cta: "FAIL" });
  return (
    <div role="group" aria-label={label} data-theme-panel={theme} className={`${theme} flex min-w-0 flex-col gap-8 rounded-container bg-background p-5 text-foreground`}>
      <h2 className="text-section">{label}</h2>

      <Section title="Button">
        <div className="flex flex-wrap items-center gap-2">
          {buttonVariants.map((variant) => (
            <Button key={variant} variant={variant}>
              {variant}
            </Button>
          ))}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {buttonSizes.map((size) => (
            <Button key={size} size={size} variant="outline">
              {size}
            </Button>
          ))}
          <Button size="icon" variant="outline" aria-label="Tambah">
            <PlusIcon />
          </Button>
          <Button>
            <PlusIcon data-icon="inline-start" />
            Dengan ikon
          </Button>
          <Button loading>Memuat</Button>
          <Button disabled>Nonaktif</Button>
        </div>
      </Section>

      <Section title="Badge and StatusBadge">
        <div className="flex flex-wrap gap-2">
          {badgeVariants.map((variant) => (
            <Badge key={variant} variant={variant}>
              {variant}
            </Badge>
          ))}
        </div>
        <div className="flex flex-wrap gap-2">
          {tones.map((tone) => (
            <StatusBadge key={tone} tone={tone}>
              {tone}
            </StatusBadge>
          ))}
        </div>
      </Section>

      <Section title="PublicationStatusBadge">
        <div className="flex flex-wrap gap-2">
          {publicationStatuses.map((status) => (
            <PublicationStatusBadge key={status} status={status} />
          ))}
          <PublicationStatusBadge status="approved" version={2} />
        </div>
      </Section>

      <Section title="Input and Field">
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor={`${uid}-name`} required>
              Nama
            </FieldLabel>
            <Input id={`${uid}-name`} defaultValue="Kopi Lereng Nusantara" aria-required="true" />
            <FieldDescription>Teks bantuan di bawah kolom.</FieldDescription>
          </Field>
          <Field data-invalid="true">
            <FieldLabel htmlFor={`${uid}-email`}>Email</FieldLabel>
            <Input id={`${uid}-email`} defaultValue="bukan-email" aria-invalid="true" aria-describedby={`${uid}-email-error`} />
            <FieldError id={`${uid}-email-error`}>Masukkan alamat email yang valid.</FieldError>
          </Field>
          <Field>
            <FieldLabel htmlFor={`${uid}-off`}>Nonaktif</FieldLabel>
            <Input id={`${uid}-off`} disabled defaultValue="Tidak bisa diubah" />
          </Field>
          <Field>
            <FieldLabel htmlFor={`${uid}-note`}>Catatan</FieldLabel>
            <Textarea id={`${uid}-note`} defaultValue="Satu sumber per baris." />
          </Field>
          <Field orientation="horizontal">
            <Checkbox id={`${uid}-check`} defaultChecked />
            <FieldLabel htmlFor={`${uid}-check`}>Pilihan dalam daftar</FieldLabel>
          </Field>
        </FieldGroup>
      </Section>

      <Section title="RadioGroup and Label">
        <RadioGroup defaultValue="a" aria-label="Pilihan">
          {["a", "b"].map((value) => (
            <Field key={value} orientation="horizontal">
              <RadioGroupItem id={`${uid}-radio-${value}`} value={value} />
              <Label htmlFor={`${uid}-radio-${value}`} className="font-normal">
                Pilihan {value.toUpperCase()}
              </Label>
            </Field>
          ))}
        </RadioGroup>
      </Section>

      <Section title="Stepper and ChoiceCardGroup">
        <div className="flex flex-col gap-6">
          {[0, 1, 2].map((current) => (
            <Stepper key={current} label={`Contoh langkah ${current + 1}`} steps={[{ id: "a", label: "Brief" }, { id: "b", label: "Character dan SKU" }, { id: "c", label: "Tinjau" }]} current={current} />
          ))}
          <ChoiceCardGroup
            name={`${uid}-mode`}
            label="Cara memulai"
            idPrefix={`${uid}-mode`}
            defaultValue="manual"
            choices={[
              { value: "manual", title: "Tulis sendiri", description: "Mulai dari Shot kosong." },
              { value: "ai", title: "Draf dengan AI", description: "AI menulis drafnya, Anda memeriksanya." },
            ]}
          />
        </div>
      </Section>

      <Section title="Switch">
        <FieldGroup>
          {[
            { key: "on", label: "Aktif", checked: true },
            { key: "off", label: "Nonaktif", checked: false },
          ].map(({ key, label, checked }) => (
            <Field key={key} orientation="horizontal">
              <Switch id={`${uid}-switch-${key}`} defaultChecked={checked} />
              <FieldLabel htmlFor={`${uid}-switch-${key}`} className="font-normal">
                Switch {label}
              </FieldLabel>
            </Field>
          ))}
          <Field orientation="horizontal">
            <Switch id={`${uid}-switch-disabled`} disabled defaultChecked />
            <FieldLabel htmlFor={`${uid}-switch-disabled`} className="font-normal">
              Switch tidak bisa diubah
            </FieldLabel>
          </Field>
        </FieldGroup>
      </Section>

      <Section title="Select">
        <Field>
          <FieldLabel>Peran</FieldLabel>
          <Select defaultValue="qc_reviewer" items={roles}>
            <SelectTrigger aria-label="Peran" className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {roles.map((role) => (
                <SelectItem key={role.value} value={role.value}>
                  {role.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
      </Section>

      <Section title="Card">
        <Card>
          <CardHeader>
            <CardTitle>Judul kartu</CardTitle>
            <CardDescription>Deskripsi singkat.</CardDescription>
          </CardHeader>
          <CardContent>Isi kartu.</CardContent>
        </Card>
      </Section>

      <Section title="Alert">
        <Alert>
          <AlertTitle>Informasi</AlertTitle>
          <AlertDescription>Pesan netral yang tidak menghalangi pekerjaan.</AlertDescription>
        </Alert>
        <Alert variant="destructive">
          <AlertTitle>Gagal</AlertTitle>
          <AlertDescription>Pesan galat dengan langkah berikutnya.</AlertDescription>
        </Alert>
      </Section>

      <Section title="Tabs">
        <Tabs defaultValue="a">
          <TabsList>
            <TabsTrigger value="a">Ringkasan</TabsTrigger>
            <TabsTrigger value="b">Riwayat</TabsTrigger>
          </TabsList>
          <TabsContent value="a" className="pt-3 text-sm">
            Isi tab pertama.
          </TabsContent>
          <TabsContent value="b" className="pt-3 text-sm">
            Isi tab kedua.
          </TabsContent>
        </Tabs>
      </Section>

      <Section title="Collapsible">
        <Collapsible className="flex flex-col gap-1">
          <h3 className="font-semibold">
            <CollapsibleTrigger className="group flex min-h-11 w-full items-center gap-2 rounded-md text-left md:min-h-9">
              <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground transition-transform group-data-[panel-open]:rotate-90" aria-hidden="true" />
              Shot 1, Hook
            </CollapsibleTrigger>
          </h3>
          <p className="pl-6 text-meta text-muted-foreground">5 dari 5 proses selesai</p>
          <CollapsibleContent className="pl-6 text-sm">Gambar awal Shot, Voice, dan Talking video milik Shot ini.</CollapsibleContent>
        </Collapsible>
      </Section>

      <Section title="Table">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Nama</TableHead>
              <TableHead>Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow>
              <TableCell>Kopi Pagi</TableCell>
              <TableCell>
                <StatusBadge tone="pass">Aktif</StatusBadge>
              </TableCell>
            </TableRow>
            <TableRow>
              <TableCell>Teh Sore</TableCell>
              <TableCell>
                <StatusBadge tone="waiting">Menunggu</StatusBadge>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </Section>

      <Section title="Avatar, Monogram and Separator">
        <div className="flex items-center gap-3">
          <Avatar>
            <AvatarFallback>RY</AvatarFallback>
          </Avatar>
          {[1, 2, 3, 4, 5, 6].map((id) => (
            <Monogram key={id} id={id} name={`Brand ${id}`} />
          ))}
          {/* Same initials, colliding ids (1 and 7): monogramTiles moves the second one to another tile. */}
          {[1, 7].map((id) => (
            <Monogram key={`same-${id}`} id={id} name={id === 1 ? "Brand Katalog" : "Brand Kosong"} tile={monogramTiles([{ id: 1, name: "Brand Katalog" }, { id: 7, name: "Brand Kosong" }]).get(id)} />
          ))}
        </div>
        <div className="flex items-center gap-3">
          <Thumbnail alt="Potret contoh" fallback="NA" />
          <Thumbnail alt="Referensi contoh" fallback={<PackageIcon className="size-5" aria-hidden="true" />} />
        </div>
        <Separator />
      </Section>

      <Section title="Skeleton and Empty">
        <div className="flex flex-col gap-2">
          <Skeleton className="h-4 w-2/3" />
          <Skeleton className="h-4 w-1/2" />
        </div>
        <div className="relative h-8 overflow-hidden rounded-lg border" data-testid="navigation-progress-demo">
          <NavigationProgress pending delay={0} className="absolute" />
        </div>
        <AppShellSkeleton className="h-72 rounded-lg" />
        <AspectRatio ratio={16 / 9} className="flex items-center justify-center rounded-lg bg-muted text-sm text-muted-foreground">
          16:9
        </AspectRatio>
        <div className="flex items-center gap-3">
          <Spinner />
          <StudioMark className="size-6" />
        </div>
        <Empty>
          <EmptyHeader>
            <EmptyTitle>Kosong</EmptyTitle>
            <EmptyDescription>Penjelasan singkat dan langkah berikutnya.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      </Section>

      <Section title="Overlays">
        <TooltipProvider>
          <div className="flex flex-wrap gap-2">
            <Dialog>
              <DialogTrigger render={<Button variant="outline" />}>Dialog</DialogTrigger>
              <DialogContent>
                <DialogHeader>
                  <DialogTitle>Judul dialog</DialogTitle>
                  <DialogDescription>Satu tugas, dengan tombol utama di kanan.</DialogDescription>
                </DialogHeader>
                <DialogFooter>
                  <DialogClose render={<Button variant="outline" />}>Batal</DialogClose>
                  <Button>Simpan</Button>
                </DialogFooter>
              </DialogContent>
            </Dialog>
            <Sheet>
              <SheetTrigger render={<Button variant="outline" />}>Sheet</SheetTrigger>
              <SheetContent>
                <SheetHeader>
                  <SheetTitle>Panel samping</SheetTitle>
                  <SheetDescription>Dipakai untuk navigasi di layar kecil.</SheetDescription>
                </SheetHeader>
              </SheetContent>
            </Sheet>
            <DropdownMenu>
              <DropdownMenuTrigger render={<Button variant="outline" size="icon" aria-label="Menu" />}>
                <MoreHorizontalIcon />
              </DropdownMenuTrigger>
              <DropdownMenuContent>
                <DropdownMenuGroup>
                  <DropdownMenuLabel>Aksi</DropdownMenuLabel>
                  <DropdownMenuItem>Ubah nama</DropdownMenuItem>
                  <DropdownMenuItem variant="destructive">Hapus</DropdownMenuItem>
                </DropdownMenuGroup>
              </DropdownMenuContent>
            </DropdownMenu>
            <Popover>
              <PopoverTrigger render={<Button variant="outline" />}>Popover</PopoverTrigger>
              <PopoverContent>
                <PopoverHeader>
                  <PopoverTitle>Judul popover</PopoverTitle>
                  <PopoverDescription>Isi kecil yang muncul di samping pemicunya.</PopoverDescription>
                </PopoverHeader>
              </PopoverContent>
            </Popover>
            <Button variant="outline" onClick={() => toast("Tersimpan.")}>
              Toast
            </Button>
            <Tooltip>
              <TooltipTrigger render={<Button variant="outline" />}>Tooltip</TooltipTrigger>
              <TooltipContent>Petunjuk singkat</TooltipContent>
            </Tooltip>
          </div>
        </TooltipProvider>
      </Section>

      <Section title="Breadcrumbs, Progress and Pagination">
        <Breadcrumbs
          crumbs={[
            { to: "/clients", label: "Client" },
            { to: "/design-system", label: "Kopi Lereng Nusantara" },
          ]}
        />
        <Breadcrumb>
          <BreadcrumbList>
            <BreadcrumbItem>
              <BreadcrumbLink href="#">Client</BreadcrumbLink>
            </BreadcrumbItem>
            <BreadcrumbSeparator />
            <BreadcrumbItem>
              <BreadcrumbEllipsis />
            </BreadcrumbItem>
            <BreadcrumbSeparator />
            <BreadcrumbItem>
              <BreadcrumbPage>Brand</BreadcrumbPage>
            </BreadcrumbItem>
          </BreadcrumbList>
        </Breadcrumb>
        <Progress value={60} aria-label="Kemajuan" />
        <Pagination>
          <PaginationContent>
            <PaginationItem>
              <PaginationPrevious href="#" />
            </PaginationItem>
            <PaginationItem>
              <PaginationLink href="#" isActive>
                1
              </PaginationLink>
            </PaginationItem>
            <PaginationItem>
              <PaginationLink href="#">2</PaginationLink>
            </PaginationItem>
            <PaginationItem>
              <PaginationNext href="#" />
            </PaginationItem>
          </PaginationContent>
        </Pagination>
      </Section>

      <Section title="NotificationBell">
        <div className="flex flex-wrap items-center gap-6">
          <NotificationBell
            unread={2}
            items={[
              { id: 1, title: "Shot 2 mencapai batas generasi", detail: "Variant 1, Kampanye Contoh, Brand Contoh", createdAt: "2026-12-15T09:30:00Z", to: "#", read: false },
              { id: 2, title: "Shot 4 mencapai batas generasi", detail: "Variant 2, Kampanye Contoh, Brand Contoh", createdAt: "2026-12-14T16:05:00Z", to: "#", read: true },
            ]}
          />
          <NotificationBell unread={0} items={[]} />
        </div>
      </Section>

      <Section title="StatTile">
        <StatGrid>
          <StatTile label="Campaign aktif" value="12" hint="Contoh angka" />
          <StatTile label="Take menunggu QC" />
          <StatTile label="Deliverable disetujui" value="3" hint="Contoh angka dengan daftarnya" to="/design-system" />
        </StatGrid>
      </Section>

      <Section title="CostLabel">
        <p className="text-meta text-muted-foreground">
          <CostLabel totals={{ estimatedMicros: 1_500_000, actualMicros: 1_320_000 }} />. A zero total renders nothing: <CostLabel totals={{ estimatedMicros: 0, actualMicros: 0 }} />(nothing here).
        </p>
      </Section>

      <Section title="EntityCard">
        <EntityGrid>
          <EntityCard to="/design-system" name="Kopi Pagi" mark={<Monogram id={1} name="Kopi Pagi" />} meta={<CostLabel totals={{ estimatedMicros: 1_500_000, actualMicros: 1_320_000 }} />} />
          <EntityCard to="/design-system" name="Teh Sore" mark={<Monogram id={2} name="Teh Sore" />} />
        </EntityGrid>
      </Section>

      <Section title="VideoCard">
        <VideoCardGrid>
          <VideoCard
            to="/design-system"
            title="Variant 1"
            meta="Video Version 2"
            badge={<StatusBadge tone="pass">Siap publikasi</StatusBadge>}
            facts={[
              { label: "QC", value: "Lulus" },
              { label: "Persetujuan", value: "Disetujui" },
              { label: "Publikasi", value: "Belum" },
            ]}
          />
          <VideoCard to="/design-system" title="Variant 2" meta="5 Shot, 30 detik" badge={<StatusBadge tone="waiting">Draf</StatusBadge>} />
        </VideoCardGrid>
      </Section>

      <Section title="BrandNav">
        <div className="w-64 rounded-lg bg-sidebar p-2 text-sidebar-foreground">
          <BrandNav brandId={1} />
        </div>
      </Section>

      <Section title="FoldedGroup">
        <FoldedGroup title="Versi sebelumnya (2)">
          <DataList>
            <DataListRow title="Serum Rose lembap 14 hari" meta="Video Version 2, Instagram @lumbung.oat" trailing={<PublicationStatusBadge status="waiting_for_approval" version={1} />} />
            <DataListRow title="Serum Rose lembap 14 hari" meta="Video Version 1, TikTok @lumbung.oat" trailing={<PublicationStatusBadge status="draft" version={1} />} />
          </DataList>
        </FoldedGroup>
      </Section>

      <Section title="DataList">
        <DataList>
          <DataListRow title="budi@contoh.id" meta="Dikirim 3 hari lalu" trailing={<StatusBadge tone="waiting">Menunggu</StatusBadge>} />
          <DataListRow to="/design-system" title="Baris tautan" meta="Seluruh baris bisa diklik" />
        </DataList>
      </Section>

      <Section title="DetailList">
        <DetailList
          items={[
            { label: "Tujuan", value: "Naikkan penjualan serum baru" },
            { label: "Bahasa", value: "Bahasa Indonesia" },
            { label: "Audiens", value: "Perempuan 25-34 tahun di kota besar" },
            { label: "Tenggat", value: "31 Januari 2027" },
          ]}
        />
        <DetailList
          stacked
          items={[
            { label: "Prompt", value: "Potret studio, cahaya lembut.\nLatar polos." },
            { label: "Model", value: "contoh-model" },
          ]}
        />
      </Section>

      <Section title="DurationTimeline">
        <div className="flex flex-col gap-5">
          <DurationTimeline
            segments={[
              { id: 1, label: "Hook", seconds: 3 },
              { id: 2, label: "Product reveal", seconds: 4 },
              { id: 3, label: "Demonstration", seconds: 6 },
              { id: 4, label: "Result detail", seconds: 4 },
              { id: 5, label: "CTA", seconds: 3 },
            ]}
            targetSeconds={30}
          />
          <DurationTimeline
            segments={[
              { id: 1, label: "Hook", seconds: 10 },
              { id: 2, label: "Demonstration", seconds: 15 },
              { id: 3, label: "CTA", seconds: 8 },
            ]}
            targetSeconds={30}
          />
          <DurationTimeline
            segments={[
              { id: 1, label: "Hook", seconds: 12 },
              { id: 2, label: "CTA", seconds: 18 },
            ]}
            targetSeconds={30}
          />
        </div>
      </Section>

      <Section title="DurationField">
        <div className="grid grid-cols-[repeat(auto-fill,minmax(10rem,1fr))] items-start gap-3">
          <DurationField label="Shot 1, Hook" seconds={3} min={1} max={60} onSave={() => {}} />
          <DurationField label="Shot 2, Demonstration" seconds={6} min={1} max={60} onSave={() => {}} saving />
          <DurationField label="Shot 3, CTA" seconds={3} min={1} max={60} onSave={() => {}} error="Isi 1 sampai 60 detik." />
          <DurationField label="Shot 4, CTA" seconds={5} min={1} max={60} onSave={() => {}} error="Belum tersimpan: Shot ini sudah diubah orang lain." onReload={() => {}} />
        </div>
      </Section>

      <Section title="ReorderRow">
        <DataList>
          <ReorderRow position={1} count={3} label="Hook" onMove={() => {}} title="Hook" meta="Presenter menyapa kamera" trailing={<StatusBadge tone="neutral">Full-AI</StatusBadge>} actions={<Button variant="outline" size="sm">Ubah</Button>} />
          <ReorderRow position={2} count={3} label="Demonstration" onMove={() => {}} title="Demonstration" meta="Tangan mengoleskan serum" trailing={<StatusBadge tone="info">Real Footage</StatusBadge>} />
          <ReorderRow position={3} count={3} label="CTA" onMove={() => {}} disabled title="CTA" meta="Dinonaktifkan selagi menyimpan" />
        </DataList>
      </Section>

      <Section title="SelectableList">
        <SelectableList
          label={`Contoh antrean ${label}`}
          items={[
            { id: 1, title: "Shot Hook", meta: "Brand Kopi Pagi, Peluncuran", trailing: "14 Des, 09.00" },
            { id: 2, title: "Shot Demonstration", meta: "Brand Kopi Pagi, Peluncuran", trailing: "14 Des, 09.05" },
            { id: 3, title: "Shot CTA", meta: "Brand Teh Hutan, Ramadan", trailing: "14 Des, 09.10" },
          ]}
          selectedId={picked}
          onSelect={setPicked}
          hint="Tekan j atau panah bawah untuk berikutnya, k atau panah atas untuk sebelumnya, Enter untuk membuka."
        />
      </Section>

      <Section title="AspectList">
        <AspectList
          aspects={[
            { key: "audio", label: "Audio", hint: "Suara jelas dan seimbang, tanpa potongan atau noise." },
            { key: "cta", label: "CTA", hint: "Ajakan bertindak jelas dan benar." },
            { key: "claims", label: "Klaim", hint: "Ucapan dan teks hanya memuat klaim yang disetujui." },
          ]}
          judgement={aspectJudgement}
          onChange={setAspectJudgement}
        />
        <AspectList
          aspects={[{ key: "identity", label: "Identity", hint: "Wajah dan sosok sama dengan Character yang dikunci." }]}
          judgement={{}}
          onChange={() => undefined}
          allPassBlocked="Putar Take ini dulu sebelum menandai semua aspek lulus."
        />
      </Section>

      <Section title="ReviewPane">
        <ReviewPane
          media={<VideoPlayer label="Contoh video yang ditinjau" src={SAMPLE_VIDEO} poster={SAMPLE_POSTER} />}
          references={[
            { name: "Nadia", meta: "Character versi 2", media: "image", src: SAMPLE_POSTER },
            { name: "Serum 30 ml", meta: "Referensi SKU versi 1", media: "image" },
          ]}
        >
          <ReviewActions verdict="Hasil: Lulus.">
            <Button className="max-md:h-11">Simpan keputusan</Button>
          </ReviewActions>
          <ReviewActions verdict="3 aspek belum dinilai." error="Keputusan belum tersimpan. Coba lagi.">
            <Button disabled className="max-md:h-11">
              Simpan keputusan
            </Button>
          </ReviewActions>
        </ReviewPane>
      </Section>

      <Section title="ToggleGroup">
        <div className="flex flex-wrap items-center gap-6">
          <ToggleGroup aria-label="Contoh penilaian aspek" defaultValue={["PASS"]}>
            <ToggleGroupItem value="PASS" variant="pass">Lulus</ToggleGroupItem>
            <ToggleGroupItem value="FAIL" variant="fail">Gagal</ToggleGroupItem>
          </ToggleGroup>
          <ToggleGroup aria-label="Contoh penilaian gagal" defaultValue={["FAIL"]}>
            <ToggleGroupItem value="PASS" variant="pass">Lulus</ToggleGroupItem>
            <ToggleGroupItem value="FAIL" variant="fail">Gagal</ToggleGroupItem>
          </ToggleGroup>
          <ToggleGroup aria-label="Contoh pilihan tampilan" defaultValue={["list"]}>
            <ToggleGroupItem value="list" variant="outline">Daftar</ToggleGroupItem>
            <ToggleGroupItem value="grid" variant="outline" disabled>Kisi</ToggleGroupItem>
          </ToggleGroup>
        </div>
      </Section>

      <Section title="GateChecklist">
        <div className="grid gap-4 md:grid-cols-2">
          <GateChecklist
            title="Syarat penguncian"
            items={[
              { key: 1, text: "Total durasi sama dengan target", done: true },
              { key: 2, text: "Setiap Shot punya aksi atau dialog", done: false, details: [{ key: "a", text: "Shot 3, Demonstration: tujuan belum ditulis.", to: "#shot-3", toLabel: "Ke Shot 3" }] },
            ]}
          />
          <GateChecklist
            failed
            title="Syarat penguncian"
            items={[
              { key: 1, text: "Total durasi sama dengan target", done: false, details: [{ key: "a", text: "Total durasi 20 detik belum sama dengan target 30 detik." }] },
              { key: 2, text: "Setiap Shot punya aksi atau dialog", done: true },
            ]}
          />
        </div>
      </Section>

      <Section title="StageStrip">
        <div className="grid gap-4 md:grid-cols-2">
          <StageStrip
            label="Tahap contoh"
            stages={[
              { key: "a", label: "Shot", state: "done" },
              { key: "b", label: "Produksi", state: "done" },
              { key: "c", label: "Take", state: "current" },
              { key: "d", label: "Video", state: "upcoming" },
              { key: "e", label: "Paket posting", state: "upcoming" },
            ]}
            next={{ title: "Pilih Selected Take untuk 2 Shot", detail: "Hanya Take dengan QC lulus yang bisa dipilih.", action: <Button className="max-md:h-11">Pilih Take</Button> }}
          />
          <StageStrip next={{ title: "Menunggu Editor mengunci", detail: "Versi ini masih draf." }} />
        </div>
      </Section>

      <Section title="VideoPlayer">
        <div className="grid max-w-md grid-cols-2 gap-3">
          <VideoPlayer label="Contoh video" placeholder="Belum ada video." />
          <VideoPlayer label="Contoh video sedang dirakit" busy placeholder="Merakit video..." />
          <VideoPlayer label="Contoh video dengan poster" src={SAMPLE_VIDEO} poster={SAMPLE_POSTER} />
          <VideoPlayer label="Contoh video tanpa poster" src={SAMPLE_VIDEO} />
        </div>
      </Section>

      <Section title="MediaTile">
        <MediaGrid>
          <MediaTile label="Contoh video" poster={SAMPLE_POSTER} onPlay={() => undefined} meta="Dihasilkan Provider, 14 Des 09.30" badges={<StatusBadge tone="pass">QC lulus</StatusBadge>} actions={<Button variant="outline" size="sm">Pilih</Button>} />
          <MediaTile label="Contoh terpilih" poster={SAMPLE_POSTER} onPlay={() => undefined} selected badges={<StatusBadge tone="info">Terpilih</StatusBadge>} />
          <MediaTile label="Contoh tanpa poster" onPlay={() => undefined} badges={<StatusBadge tone="waiting">Belum ditinjau</StatusBadge>} />
          <MediaTile label="Contoh dihapus permanen" onPlay={() => undefined} playable={false} badges={<StatusBadge tone="neutral">Media sudah dihapus permanen</StatusBadge>} />
          <MediaTile label="Contoh diputar" onPlay={() => undefined} player={<VideoPlayer label="Contoh diputar" src={SAMPLE_VIDEO} poster={SAMPLE_POSTER} />} />
        </MediaGrid>
      </Section>

      <Section title="PurgedMedia">
        <div className="w-48">
          <AspectRatio ratio={16 / 10} className="overflow-hidden rounded-lg bg-muted">
            <PurgedMedia />
          </AspectRatio>
        </div>
      </Section>

      <Section title="ConfirmDialog">
        <ShowcaseConfirm />
      </Section>

      <Section title="TypedConfirmDialog">
        <ShowcaseTypedConfirm />
      </Section>

      <Section title="EmptyState">
        <EmptyState title="Belum ada data" description="Apa yang akan tampil di sini." action={<Button variant="outline">Aksi berikutnya</Button>} />
      </Section>
    </div>
  );
}

/** The living reference for the design system. In the navigation for Agency staff only (other roles get the missing-page answer); DESIGN.md lists the same components. */
export function DesignSystemPage() {
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Design system" description="Semua komponen Studio dengan keadaannya, dalam tema terang dan gelap." actions={<ThemeToggle variant="button" />} />
      <div className="grid gap-6 xl:grid-cols-2">
        <ThemePanel theme="light" label="Tema terang" />
        <ThemePanel theme="dark" label="Tema gelap" />
      </div>
    </div>
  );
}
