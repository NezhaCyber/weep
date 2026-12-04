// Package utilities 提供与业务无关的输出与终端能力：
// 着色、排版、日志前缀、步骤追踪、动态进度、命令注册与分发。
//
// 之所以单独成包：functions 下的每个子命令都要输出「长什么样」的东西，
// 如果各自 fmt.Printf，编码、颜色与 NO_COLOR 行为就会逐渐走偏。
// 所有 UI 文本统一经过这里的出口，管道里永远是纯文本。
package utilities
