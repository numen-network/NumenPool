//! Canonical PoScan replay. Inputs: 32-byte pre-hash, 32-byte nonce (Stratum BE).
use poscan::Compute;
use primitive_types::{H256, U256};

fn main() {
    let args: Vec<_> = std::env::args().collect();
    if args.len() != 3 {
        eprintln!("usage: numen-poscan-verifier PRE_HASH NONCE_BE");
        std::process::exit(2);
    }
    let parse = |s: &str| -> Option<[u8; 32]> {
        let mut bytes = [0u8; 32];
        hex::decode_to_slice(s, &mut bytes).ok()?;
        Some(bytes)
    };
    let (Some(pre), Some(nonce)) = (parse(&args[1]), parse(&args[2])) else {
        eprintln!("invalid input"); std::process::exit(2);
    };
    match (Compute { pre_hash: H256(pre), nonce: U256::from_big_endian(&nonce) }).work() {
        Some(work) => println!("{}", hex::encode(work.as_bytes())),
        None => std::process::exit(3),
    }
}
