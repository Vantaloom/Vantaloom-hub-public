import { motion } from "motion/react"

/**
 * 参考视频最具辨识度的文字入场：逐词光学对焦（Word-by-Word Optical Blur Reveal）。
 *
 * 从 f_002 / f_011 / f_022 / f_038 逐帧观察到的特征：
 * - 每个词依次从 blur(10px) + opacity(0.08) + y(8px) 柔焦对焦到清晰态
 * - 使用偏快的 ease-out 曲线 [0.22, 1, 0.36, 1]，词间隔约 45ms~65ms
 * - 支持给特定词段指定灰度（muted）或强调色（如 f_011 的暗红 #8F221C）
 */
export interface TextToken {
  text: string
  className?: string
  breakAfter?: boolean
}

export const EASE_GALLERY = [0.22, 1, 0.36, 1] as const
export const SPRING_TACTILE = {
  type: "spring" as const,
  stiffness: 220,
  damping: 26,
  mass: 0.9,
}

export function BlurRevealText({
  tokens,
  className = "",
  stagger = 0.055,
  delay = 0,
  immediate = false,
  as: Tag = "div",
}: {
  tokens: (string | TextToken)[]
  className?: string
  stagger?: number
  delay?: number
  immediate?: boolean
  as?: "h1" | "h2" | "h3" | "p" | "div"
}) {
  const normalized: TextToken[] = []
  for (const item of tokens) {
    if (typeof item === "string") {
      const words = item.split(" ")
      words.forEach((w) => {
        if (w) normalized.push({ text: w })
      })
    } else {
      const words = item.text.split(" ")
      words.forEach((w, idx) => {
        if (!w) return
        normalized.push({
          text: w,
          className: item.className,
          breakAfter: idx === words.length - 1 ? item.breakAfter : false,
        })
      })
    }
  }

  const isCjkOrPunct = (ch: string) => /[\u3000-\u303f\u4e00-\u9fff\uff00-\uffef]/.test(ch)

  return (
    <Tag className={className}>
      {normalized.map((tok, i) => {
        const next = normalized[i + 1]
        const needsSpace =
          !tok.breakAfter &&
          Boolean(next) &&
          !(
            isCjkOrPunct(tok.text.charAt(tok.text.length - 1)) &&
            isCjkOrPunct(next.text.charAt(0))
          )

        return (
          <span key={`${tok.text}-${i}`} className="inline">
            <motion.span
              className={`inline-block will-change-[transform,opacity,filter] ${tok.className ?? ""}`}
              initial={{ opacity: 0, y: 10, filter: "blur(9px)" }}
              {...(immediate
                ? { animate: { opacity: 1, y: 0, filter: "blur(0px)" } }
                : {
                    whileInView: { opacity: 1, y: 0, filter: "blur(0px)" },
                    viewport: { once: true, amount: 0.35 },
                  })}
              transition={{
                duration: 0.62,
                delay: delay + i * stagger,
                ease: EASE_GALLERY,
              }}
            >
              {tok.text}
            </motion.span>
            {tok.breakAfter ? <br /> : needsSpace ? " " : ""}
          </span>
        )
      })}
    </Tag>
  )
}
