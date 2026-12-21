import { Box, FormControl, InputLabel, MenuItem, Select, TextField } from '@mui/material'
import CheckIcon from '@mui/icons-material/Check'
import { optionCount, optionLabel, optionValue, type Option } from '../filterOptions'

type SingleProps = { multiple?: false; value: string; onChange: (v: string) => void }
type MultipleProps = { multiple: true; value: string[]; onChange: (v: string[]) => void }

function OptionText({ option }: { option: Option }) {
  const count = optionCount(option)
  return (
    <>
      {optionLabel(option)}
      {count !== undefined && (
        <>
          {' '}
          <Box component="span" sx={{ color: 'text.secondary' }}>
            ({count})
          </Box>
        </>
      )}
    </>
  )
}

// FilterSelect is a labelled filter dropdown. With multiple, several values can be selected (the
// API ORs them); the selection shows as a comma list and selected options carry a check mark.
export function FilterSelect({ label, options, ...props }: { label: string; options: Option[] | undefined } & (SingleProps | MultipleProps)) {
  const id = `filter-${label.toLowerCase().replace(/\s+/g, '-')}`
  const opts = options ?? []
  const labelOf = (v: string) => {
    const o = opts.find((x) => optionValue(x) === v)
    return o ? optionLabel(o) : v
  }

  if (props.multiple) {
    const { value, onChange } = props
    const extra = value.filter((v) => !opts.some((o) => optionValue(o) === v))
    return (
      <FormControl size="small" sx={{ minWidth: 150, maxWidth: 240 }}>
        <InputLabel id={`${id}-label`}>{label}</InputLabel>
        <Select
          multiple
          labelId={`${id}-label`}
          id={id}
          label={label}
          value={value}
          renderValue={(sel) => sel.map(labelOf).join(', ')}
          onChange={(e) => {
            const v = e.target.value
            onChange(typeof v === 'string' ? v.split(',') : v)
          }}
        >
          {[...extra, ...opts].map((o) => {
            const v = optionValue(o)
            const selected = value.includes(v)
            return (
              <MenuItem key={v} value={v}>
                <CheckIcon fontSize="small" sx={{ mr: 1, visibility: selected ? 'visible' : 'hidden' }} aria-hidden />
                <OptionText option={o} />
              </MenuItem>
            )
          })}
        </Select>
      </FormControl>
    )
  }

  const { value, onChange } = props
  return (
    <FormControl size="small" sx={{ minWidth: 150, maxWidth: 240 }}>
      <InputLabel id={`${id}-label`}>{label}</InputLabel>
      <Select labelId={`${id}-label`} id={id} label={label} value={value} onChange={(e) => onChange(e.target.value)}>
        <MenuItem value="">All</MenuItem>
        {value && !opts.some((o) => optionValue(o) === value) && <MenuItem value={value}>{value}</MenuItem>}
        {opts.map((o) => (
          <MenuItem key={optionValue(o)} value={optionValue(o)}>
            <OptionText option={o} />
          </MenuItem>
        ))}
      </Select>
    </FormControl>
  )
}

export function SearchBox({
  value,
  onChange,
  label = 'Search',
  inputRef,
}: {
  value: string
  onChange: (v: string) => void
  label?: string
  inputRef?: React.Ref<HTMLInputElement>
}) {
  return <TextField size="small" type="search" label={label} value={value} inputRef={inputRef} onChange={(e) => onChange(e.target.value)} sx={{ minWidth: 240 }} />
}
