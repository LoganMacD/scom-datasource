/**
 * An instance's name with the qualifier that tells same-named instances apart,
 * e.g. "C: (server01.example.test)" for one of many computers' "C:" disks.
 * The qualifier is the instance's SCOM path, or a top-level instance's Name
 * when that adds something (see entityQualifierSQL in pkg/scom/instances.go).
 * Without one the name is returned unchanged.
 */
export function qualifiedName(name: string, qualifier?: string): string {
  return qualifier ? `${name} (${qualifier})` : name;
}
