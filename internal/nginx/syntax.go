package nginx

import "fmt"

// ValidateConfigSyntax performs a lightweight structural check when nginx -t is unavailable.
// It does not validate directive names, arguments or contexts.
func ValidateConfigSyntax(content string) error {
	depth, line := 0, 1
	var quote byte
	var escaped, comment, pending, token, variable bool
	for i := 0; i < len(content); i++ {
		ch := content[i]
		if ch == '\n' {
			line++
		}
		if comment {
			if ch == '\n' {
				comment = false
			}
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped, pending, token = true, true, true
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if variable {
			if ch == '}' {
				variable = false
			}
			continue
		}
		switch ch {
		case '\'', '"':
			quote, pending, token = ch, true, true
		case ' ', '\t', '\r', '\n':
			token = false
		case '#':
			if !token {
				comment = true
			}
		case '$':
			pending, token = true, true
			if i+1 < len(content) && content[i+1] == '{' {
				variable = true
				i++
			}
		case '{', ';':
			if !pending {
				return fmt.Errorf("第 %d 行：缺少 Nginx 指令", line)
			}
			if ch == '{' {
				depth++
			}
			pending, token = false, false
		case '}':
			if pending {
				return fmt.Errorf("第 %d 行：Nginx 指令缺少分号", line)
			}
			depth--
			if depth < 0 {
				return fmt.Errorf("第 %d 行：多余的右大括号", line)
			}
			token = false
		default:
			pending, token = true, true
		}
	}
	if quote != 0 || escaped || variable {
		return fmt.Errorf("第 %d 行：Nginx 引号、转义或变量未闭合", line)
	}
	if pending {
		return fmt.Errorf("第 %d 行：Nginx 指令缺少分号", line)
	}
	if depth != 0 {
		return fmt.Errorf("配置块大括号未配对")
	}
	return nil
}
