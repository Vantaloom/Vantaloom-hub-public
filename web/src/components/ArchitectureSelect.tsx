import { useLocale } from "../i18n/LocaleContext"
import { PrismSelect } from "./prism/PrismPrimitives"

const architectures = [
  { value: "amd64", label: "x64" },
  { value: "arm64", label: "ARM64" },
]

export function ArchitectureSelect({ value, onChange, above = false }: {
  value: string
  onChange: (value: string) => void
  above?: boolean
}) {
  const { t } = useLocale()
  return (
    <PrismSelect
      className="w-32 shrink-0"
      ariaLabel={t("Processor architecture", "处理器架构")}
      prefixLabel="CPU"
      value={value}
      options={architectures}
      onChange={onChange}
      above={above}
    />
  )
}
