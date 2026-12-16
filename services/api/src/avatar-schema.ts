/**
 * A small JSON Schema checker for the Avatar Pack manifest schema
 * (hardware/screen-agent-go/avatar/standard/avatar-pack.schema.json). It
 * implements exactly the keywords that schema uses, so the shipped schema file
 * stays the single description of the manifest shape instead of a hand-written
 * copy that could drift. An unknown keyword throws: a schema that grows a
 * feature this checker lacks must fail loudly, not pass silently.
 */
export type Json = null | boolean | number | string | Json[] | { [key: string]: Json }
type Schema = { [key: string]: Json }

const handled = new Set([
  '$schema', '$id', '$defs', '$ref', 'title', 'description', 'type', 'enum', 'const', 'pattern', 'minLength', 'maxLength',
  'minimum', 'maximum', 'minItems', 'maxItems', 'minProperties', 'required', 'properties', 'additionalProperties', 'items',
  'allOf', 'anyOf', 'if', 'then', 'not',
])

function isObject(value: Json | undefined): value is { [key: string]: Json } {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function equal(a: Json, b: Json): boolean { return JSON.stringify(a) === JSON.stringify(b) }

function typeMatches(type: string, value: Json): boolean {
  switch (type) {
    case 'string': return typeof value === 'string'
    case 'boolean': return typeof value === 'boolean'
    case 'integer': return typeof value === 'number' && Number.isInteger(value)
    case 'number': return typeof value === 'number'
    case 'array': return Array.isArray(value)
    case 'object': return isObject(value)
    default: throw new Error(`schema type ${type} is not implemented`)
  }
}

export class SchemaChecker {
  constructor(private readonly root: Schema) {}

  /** Returns the list of violations, empty when `value` is valid. */
  validate(value: Json): string[] {
    const errors: string[] = []
    this.check(this.root, value, '$', errors)
    return errors
  }

  private resolve(reference: string): Schema {
    let node: Json = this.root
    for (const part of reference.replace(/^#\/?/, '').split('/').filter(Boolean)) {
      if (!isObject(node) || !(part in node)) throw new Error(`unresolved $ref ${reference}`)
      node = node[part]!
    }
    if (!isObject(node)) throw new Error(`$ref ${reference} is not a schema`)
    return node
  }

  private passes(schema: Schema, value: Json, path: string): boolean {
    const errors: string[] = []
    this.check(schema, value, path, errors)
    return errors.length === 0
  }

  private check(schema: Schema, value: Json, path: string, errors: string[]): void {
    for (const key of Object.keys(schema)) if (!handled.has(key)) throw new Error(`schema keyword ${key} is not implemented`)
    if (typeof schema.$ref === 'string') this.check(this.resolve(schema.$ref), value, path, errors)
    if ('type' in schema && !typeMatches(schema.type as string, value)) { errors.push(`${path}: expected ${String(schema.type)}`); return }
    if ('const' in schema && !equal(schema.const!, value)) errors.push(`${path}: must be ${JSON.stringify(schema.const)}`)
    if (Array.isArray(schema.enum) && !schema.enum.some((option) => equal(option, value))) errors.push(`${path}: not one of the allowed values`)
    this.scalar(schema, value, path, errors)
    if (Array.isArray(value)) this.array(schema, value, path, errors)
    if (isObject(value)) this.object(schema, value, path, errors)
    this.combine(schema, value, path, errors)
  }

  private scalar(schema: Schema, value: Json, path: string, errors: string[]): void {
    if (typeof value === 'string') {
      const length = [...value].length
      if (typeof schema.minLength === 'number' && length < schema.minLength) errors.push(`${path}: shorter than ${schema.minLength}`)
      if (typeof schema.maxLength === 'number' && length > schema.maxLength) errors.push(`${path}: longer than ${schema.maxLength}`)
      if (typeof schema.pattern === 'string' && !new RegExp(schema.pattern, 'u').test(value)) errors.push(`${path}: does not match ${schema.pattern}`)
    }
    if (typeof value === 'number') {
      if (typeof schema.minimum === 'number' && value < schema.minimum) errors.push(`${path}: below ${schema.minimum}`)
      if (typeof schema.maximum === 'number' && value > schema.maximum) errors.push(`${path}: above ${schema.maximum}`)
    }
  }

  private array(schema: Schema, value: Json[], path: string, errors: string[]): void {
    if (typeof schema.minItems === 'number' && value.length < schema.minItems) errors.push(`${path}: fewer than ${schema.minItems} items`)
    if (typeof schema.maxItems === 'number' && value.length > schema.maxItems) errors.push(`${path}: more than ${schema.maxItems} items`)
    if (isObject(schema.items)) value.forEach((item, index) => this.check(schema.items as Schema, item, `${path}[${index}]`, errors))
  }

  private object(schema: Schema, value: { [key: string]: Json }, path: string, errors: string[]): void {
    const keys = Object.keys(value)
    if (typeof schema.minProperties === 'number' && keys.length < schema.minProperties) errors.push(`${path}: fewer than ${schema.minProperties} properties`)
    if (Array.isArray(schema.required)) for (const name of schema.required) if (!(name as string in value)) errors.push(`${path}: missing ${String(name)}`)
    const properties = isObject(schema.properties) ? schema.properties : {}
    for (const key of keys) {
      const sub = properties[key]
      if (isObject(sub)) this.check(sub, value[key]!, `${path}.${key}`, errors)
      else if (schema.additionalProperties === false) errors.push(`${path}: unknown field ${key}`)
    }
  }

  private combine(schema: Schema, value: Json, path: string, errors: string[]): void {
    if (Array.isArray(schema.allOf)) for (const sub of schema.allOf) this.check(sub as Schema, value, path, errors)
    if (Array.isArray(schema.anyOf) && !schema.anyOf.some((sub) => this.passes(sub as Schema, value, path))) errors.push(`${path}: matches none of the alternatives`)
    if (isObject(schema.not) && this.passes(schema.not, value, path)) errors.push(`${path}: matches a forbidden shape`)
    if (isObject(schema.if) && this.passes(schema.if, value, path) && isObject(schema.then)) this.check(schema.then, value, path, errors)
  }
}
