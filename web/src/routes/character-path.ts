/** Names a Character Version. Without a `brandId` the Character is the Agency's, on /agency/characters. */
export type VersionPath = { brandId?: number; characterId: number; version: number };

/** The API route of a Character Version, by its owner. Only an address that names no Brand is the Agency's. */
export const versionRoute = (path: VersionPath) =>
  path.brandId === undefined
    ? ("/agency/characters/{characterId}/versions/{version}" as const)
    : ("/brands/{brandId}/characters/{characterId}/versions/{version}" as const);
