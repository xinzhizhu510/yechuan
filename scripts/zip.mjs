import { crc32 } from "node:zlib";

// 使用 Node 内置 CRC32 生成标准 Store ZIP，手册与集成验证无需 Python、zip 或第三方依赖。
export function pack(files) {
  const body = [],
    directory = [];
  let offset = 0;
  for (const [path, value] of files) {
    const name = Buffer.from(path),
      data = Buffer.from(value);
    const header = Buffer.alloc(30);
    header.writeUInt32LE(0x04034b50);
    header.writeUInt16LE(20, 4);
    header.writeUInt16LE(0x800, 6);
    header.writeUInt32LE(crc32(data), 14);
    header.writeUInt32LE(data.length, 18);
    header.writeUInt32LE(data.length, 22);
    header.writeUInt16LE(name.length, 26);
    const desc = Buffer.alloc(46);
    desc.writeUInt32LE(0x02014b50);
    desc.writeUInt16LE(20, 4);
    header.copy(desc, 6, 4);
    desc.writeUInt32LE(offset, 42);
    body.push(header, name, data);
    directory.push(desc, name);
    offset += header.length + name.length + data.length;
  }
  const end = Buffer.alloc(22);
  const central = Buffer.concat(directory);
  end.writeUInt32LE(0x06054b50);
  end.writeUInt16LE(files.length, 8);
  end.writeUInt16LE(files.length, 10);
  end.writeUInt32LE(central.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...body, central, end]);
}
